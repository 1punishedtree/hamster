package dsm

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const copyChunk = 1 << 20

// Pacer pauses a transfer between chunks. Wait blocks while paused and returns
// ctx.Err() when the caller cancels. PauseSignal is closed when a pause starts
// so an in-flight request can be stopped and later resumed.
type Pacer interface {
	Paused() bool
	Wait(context.Context) error
	PauseSignal() <-chan struct{}
}

func waitPace(ctx context.Context, pacer Pacer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if pacer == nil {
		return nil
	}
	return pacer.Wait(ctx)
}

// pauseInterrupted reports that err happened because the transfer was paused
// (or its request was cancelled for a pause), not because the caller gave up.
func pauseInterrupted(err error, parent, request context.Context, pacer Pacer) bool {
	if err == nil || parent.Err() != nil || pacer == nil {
		return false
	}
	if pacer.Paused() {
		return true
	}
	return request.Err() != nil && errors.Is(err, context.Canceled)
}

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
// A non-nil pacer can pause between chunks. The next request resumes with Range
// when the server accepts it, and starts over when the server returns 200.
func (c *Client) Download(ctx context.Context, rawURL string, progress func(float64), pacer Pacer) (string, string, error) {
	var (
		file     *os.File
		tempPath string
		filename = "download"
		received int64
		expected int64 = -1
		last     time.Time
	)
	fail := func(err error) (string, string, error) {
		if file != nil {
			file.Close()
		}
		if tempPath != "" {
			os.Remove(tempPath)
		}
		return "", "", err
	}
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
		if received < expected && now.Sub(last) < 120*time.Millisecond {
			return
		}
		last = now
		value := float64(received) / float64(expected)
		if value > 1 {
			value = 1
		}
		progress(value)
	}

	for {
		if err := waitPace(ctx, pacer); err != nil {
			return fail(err)
		}
		reqCtx, cancelReq := context.WithCancel(ctx)
		if pacer != nil {
			signal := pacer.PauseSignal()
			go func() {
				select {
				case <-reqCtx.Done():
				case <-signal:
					cancelReq()
				}
			}()
		}
		req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
		if err != nil {
			cancelReq()
			return fail(err)
		}
		if received > 0 {
			req.Header.Set("Range", fmt.Sprintf("bytes=%d-", received))
		}
		res, err := c.transfer().Do(req)
		if err != nil {
			cancelReq()
			if pauseInterrupted(err, ctx, reqCtx, pacer) {
				continue
			}
			return fail(err)
		}

		status := res.StatusCode
		switch {
		case received > 0 && status == http.StatusOK:
			if err := file.Truncate(0); err != nil {
				res.Body.Close()
				cancelReq()
				return fail(err)
			}
			if _, err := file.Seek(0, io.SeekStart); err != nil {
				res.Body.Close()
				cancelReq()
				return fail(err)
			}
			received = 0
			if res.ContentLength >= 0 {
				expected = res.ContentLength
			}
		case status == http.StatusPartialContent:
			if total, ok := totalFromContentRange(res.Header.Get("Content-Range")); ok {
				expected = total
			} else if res.ContentLength >= 0 {
				expected = received + res.ContentLength
			}
		case status < 200 || status >= 300:
			_, _ = io.Copy(io.Discard, res.Body)
			res.Body.Close()
			cancelReq()
			return fail(&HTTPError{Status: status})
		default:
			if res.ContentLength >= 0 {
				expected = res.ContentLength
			}
		}

		if file == nil {
			filename = filenameFromHeader(res.Header.Get("Content-Disposition"))
			tempPath = filepath.Join(os.TempDir(), "Hamster-"+newID()+"-"+filename)
			file, err = os.Create(tempPath)
			if err != nil {
				res.Body.Close()
				cancelReq()
				return fail(err)
			}
		}

		buf := make([]byte, copyChunk)
		stopped := false
		for {
			if ctx.Err() != nil {
				res.Body.Close()
				cancelReq()
				return fail(ctx.Err())
			}
			if pacer != nil && pacer.Paused() {
				stopped = true
				break
			}
			n, readErr := res.Body.Read(buf)
			if n > 0 {
				if _, err := file.Write(buf[:n]); err != nil {
					res.Body.Close()
					cancelReq()
					return fail(err)
				}
				received += int64(n)
				report(false)
			}
			if readErr == io.EOF {
				res.Body.Close()
				cancelReq()
				if err := file.Close(); err != nil {
					os.Remove(tempPath)
					return "", "", err
				}
				report(true)
				return tempPath, filename, nil
			}
			if readErr != nil {
				if pauseInterrupted(readErr, ctx, reqCtx, pacer) {
					stopped = true
					break
				}
				res.Body.Close()
				cancelReq()
				return fail(readErr)
			}
		}
		res.Body.Close()
		cancelReq()
		if !stopped {
			return fail(errors.New("download stopped"))
		}
	}
}

func totalFromContentRange(header string) (int64, bool) {
	header = strings.TrimSpace(header)
	if len(header) < len("bytes 0-0/0") || !strings.EqualFold(header[:len("bytes")], "bytes") {
		return 0, false
	}
	slash := strings.LastIndex(header, "/")
	if slash < 0 || slash+1 >= len(header) {
		return 0, false
	}
	total := header[slash+1:]
	if total == "*" {
		return 0, false
	}
	n, err := strconv.ParseInt(total, 10, 64)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}

// Upload builds a multipart body on disk and POSTs it. Fields are sorted by key.
// The file part is always named "file" and comes last.
func (c *Client) Upload(ctx context.Context, rawURL, filePath string, fields map[string]string, progress func(float64), pacer Pacer) ([]byte, error) {
	fileName := filepath.Base(filePath)
	bodyPath, err := writeMultipart(ctx, filePath, fileName, fields, pacer)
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
		ctx:      ctx,
		r:        body,
		total:    info.Size(),
		progress: progress,
		pacer:    pacer,
	})
	if err != nil {
		return nil, err
	}
	req.ContentLength = info.Size()
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundaryFrom(bodyPath))

	// A pause blocks inside the request body. The client's overall timeout would
	// count that idle time and abort a long pause, so a paced upload has none.
	// Cancelling ctx still stops it.
	client := c.transfer()
	if pacer != nil {
		paced := *client
		paced.Timeout = 0
		client = &paced
	}
	res, err := client.Do(req)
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
func writeMultipart(ctx context.Context, filePath, fileName string, fields map[string]string, pacer Pacer) (string, error) {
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
		if err := waitPace(ctx, pacer); err != nil {
			return "", err
		}
		if err := writeField(out, boundary, key, fields[key]); err != nil {
			return "", err
		}
	}
	if err := writeFilePart(ctx, out, boundary, filePath, fileName, pacer); err != nil {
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

func writeFilePart(ctx context.Context, w io.Writer, boundary, filePath, fileName string, pacer Pacer) error {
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
		if err := waitPace(ctx, pacer); err != nil {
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
	ctx      context.Context
	r        io.Reader
	total    int64
	sent     int64
	last     time.Time
	progress func(float64)
	pacer    Pacer
}

func (p *progressReader) Read(buf []byte) (int, error) {
	if p.ctx != nil {
		if err := waitPace(p.ctx, p.pacer); err != nil {
			return 0, err
		}
	}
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
