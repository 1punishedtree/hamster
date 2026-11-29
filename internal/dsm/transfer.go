package dsm

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const copyChunk = 1 << 20

// DownloadBytes fetches a bounded response into memory. Non-2xx is an HTTPError.
func (c *Client) DownloadBytes(ctx context.Context, rawURL string, maxBytes int64) ([]byte, error) {
	if maxBytes <= 0 || maxBytes == int64(^uint64(0)>>1) {
		return nil, fmt.Errorf("invalid download size limit")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	res, err := c.transfer().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, res.Body)
		return nil, &HTTPError{Status: res.StatusCode}
	}
	if res.ContentLength > maxBytes {
		return nil, ErrDownloadTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > maxBytes {
		return nil, ErrDownloadTooLarge
	}
	return body, nil
}

// DownloadStream opens a DSM download response for a media player. It forwards
// byte-range requests and leaves body reading to the caller's request context.
func (c *Client) DownloadStream(ctx context.Context, rawURL, rangeHeader string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	if rangeHeader != "" {
		req.Header.Set("Range", rangeHeader)
	}
	client := c.transfer()
	client.Timeout = 0
	return client.Do(req)
}

// Download fetches rawURL into a unique temp file. Non-2xx is an HTTPError.
// A 2xx JSON error document is still saved; DSM sometimes does that.
// filename is the last path component of Content-Disposition, or "download".
func (c *Client) Download(ctx context.Context, rawURL string, progress func(float64)) (tempPath, filename string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", "", err
	}
	res, err := c.transfer().Do(req)
	if err != nil {
		return "", "", err
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		_, _ = io.Copy(io.Discard, res.Body)
		return "", "", &HTTPError{Status: res.StatusCode}
	}
	filename = filenameFromHeader(res.Header.Get("Content-Disposition"))
	tempPath = filepath.Join(os.TempDir(), "Hamster-"+newID()+"-"+filename)
	file, err := os.Create(tempPath)
	if err != nil {
		return "", "", err
	}
	defer file.Close()

	expected := res.ContentLength
	var received int64
	buf := make([]byte, copyChunk)
	var last time.Time
	report := func(done bool) {
		if progress == nil {
			return
		}
		if done {
			progress(1)
			return
		}
		if expected <= 0 {
			return
		}
		now := time.Now()
		if now.Sub(last) < 120*time.Millisecond {
			return
		}
		last = now
		progress(float64(received) / float64(expected))
	}
	for {
		if err := ctx.Err(); err != nil {
			_ = os.Remove(tempPath)
			return "", "", err
		}
		n, readErr := res.Body.Read(buf)
		if n > 0 {
			if _, err := file.Write(buf[:n]); err != nil {
				_ = os.Remove(tempPath)
				return "", "", err
			}
			received += int64(n)
			report(false)
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			_ = os.Remove(tempPath)
			return "", "", readErr
		}
	}
	report(true)
	return tempPath, filename, nil
}

// Upload builds a multipart body on disk and POSTs it. Fields are sorted by key.
// The file part is always named "file" and comes last.
func (c *Client) Upload(ctx context.Context, rawURL, filePath string, fields map[string]string, progress func(float64)) ([]byte, error) {
	fileName := filepath.Base(filePath)
	bodyPath, err := writeMultipart(ctx, filePath, fileName, fields)
	if err != nil {
		return nil, err
	}
	defer os.Remove(bodyPath)

	body, err := os.Open(bodyPath)
	if err != nil {
		return nil, err
	}
	defer body.Close()
	info, err := body.Stat()
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, &progressReader{
		r:        body,
		total:    info.Size(),
		progress: progress,
	})
	if err != nil {
		return nil, err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundaryFrom(bodyPath))

	res, err := c.transfer().Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	payload, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return nil, &HTTPError{Status: res.StatusCode}
	}
	if progress != nil {
		progress(1)
	}
	return payload, nil
}

func (c *Client) transfer() *http.Client {
	base := c.httpClient()
	return &http.Client{
		Transport:     base.Transport,
		CheckRedirect: base.CheckRedirect,
		Timeout:       base.Timeout,
	}
}

// boundary is stored next to the temp file as a sidecar name: the file is
// "{temp}/{boundary}.body" so the request can repeat the same boundary.
func writeMultipart(ctx context.Context, filePath, fileName string, fields map[string]string) (string, error) {
	boundary := "Boundary-" + newID()
	bodyPath := filepath.Join(os.TempDir(), boundary+".body")
	out, err := os.Create(bodyPath)
	if err != nil {
		return "", err
	}
	failed := true
	defer func() {
		out.Close()
		if failed {
			os.Remove(bodyPath)
		}
	}()

	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if err := writeField(out, boundary, key, fields[key]); err != nil {
			return "", err
		}
	}
	if err := writeFilePart(ctx, out, boundary, filePath, fileName); err != nil {
		return "", err
	}
	if _, err := fmt.Fprintf(out, "--%s--\r\n", boundary); err != nil {
		return "", err
	}
	failed = false
	return bodyPath, nil
}

func boundaryFrom(bodyPath string) string {
	base := filepath.Base(bodyPath)
	return strings.TrimSuffix(base, ".body")
}

func writeField(w io.Writer, boundary, key, value string) error {
	_, err := fmt.Fprintf(w, "--%s\r\nContent-Disposition: form-data; name=\"%s\"\r\n\r\n%s\r\n", boundary, escapeDisp(key), value)
	return err
}

func writeFilePart(ctx context.Context, w io.Writer, boundary, filePath, fileName string) error {
	if _, err := fmt.Fprintf(w, "--%s\r\nContent-Disposition: form-data; name=\"file\"; filename=\"%s\"\r\nContent-Type: application/octet-stream\r\n\r\n", boundary, escapeDisp(fileName)); err != nil {
		return err
	}
	in, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer in.Close()
	buf := make([]byte, copyChunk)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, readErr := in.Read(buf)
		if n > 0 {
			if _, err := w.Write(buf[:n]); err != nil {
				return err
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	_, err = io.WriteString(w, "\r\n")
	return err
}

func escapeDisp(value string) string {
	value = strings.ReplaceAll(value, "\r", "_")
	value = strings.ReplaceAll(value, "\n", "_")
	value = strings.ReplaceAll(value, `"`, "%22")
	return value
}

func newID() string {
	buf := make([]byte, 16)
	_, _ = rand.Read(buf)
	buf[6] = (buf[6] & 0x0f) | 0x40
	buf[8] = (buf[8] & 0x3f) | 0x80
	return fmt.Sprintf("%X-%X-%X-%X-%X", buf[0:4], buf[4:6], buf[6:8], buf[8:10], buf[10:])
}

func filenameFromHeader(header string) string {
	name := ""
	if header != "" {
		_, params, err := mime.ParseMediaType(header)
		if err == nil {
			if decoded, ok := params["filename"]; ok {
				name = decoded
			}
		}
		if name == "" {
			// filename*=UTF-8''...
			lower := strings.ToLower(header)
			if i := strings.Index(lower, "filename*="); i >= 0 {
				raw := header[i+len("filename*="):]
				if semi := strings.Index(raw, ";"); semi >= 0 {
					raw = raw[:semi]
				}
				raw = strings.Trim(raw, `"`)
				if parts := strings.SplitN(raw, "''", 2); len(parts) == 2 {
					if decoded, err := url.QueryUnescape(parts[1]); err == nil {
						name = decoded
					}
				}
			}
		}
	}
	if strings.HasPrefix(name, "=?") {
		// RFC 2047 encoded word, e.g. =?UTF-8?B?...?=
		if decoded, err := new(mime.WordDecoder).DecodeHeader(name); err == nil {
			name = decoded
		}
	} else if strings.Contains(name, "%") {
		// Percent-encoded name; invalid escapes leave the name untouched.
		if decoded, err := url.PathUnescape(name); err == nil {
			name = decoded
		}
	}
	name = path.Base(strings.ReplaceAll(name, "\\", "/"))
	if name == "" || name == "." || name == "/" || name == ".." {
		return "download"
	}
	return name
}

type progressReader struct {
	r        io.Reader
	total    int64
	sent     int64
	last     time.Time
	progress func(float64)
}

func (p *progressReader) Read(buf []byte) (int, error) {
	n, err := p.r.Read(buf)
	if n > 0 && p.progress != nil && p.total > 0 {
		p.sent += int64(n)
		now := time.Now()
		if p.sent >= p.total || now.Sub(p.last) >= 120*time.Millisecond {
			p.last = now
			value := float64(p.sent) / float64(p.total)
			if value > 1 {
				value = 1
			}
			p.progress(value)
		}
	}
	return n, err
}
