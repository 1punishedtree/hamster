package dsm

import (
	"bytes"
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

// Upload streams a multipart body straight from the file. Copying it into a
// temp file first would need a second copy of a multi-gigabyte upload on
// disk, and that copy failed before any byte reached the NAS.
// Fields are sorted by key. The file part is named "file" and comes last.
// Content-Length is the exact body size; DSM rejects a mismatch (code 1800).
// The client timeout is cleared: a 60s limit cannot carry a large file, and
// a pause blocks inside the body. Cancelling ctx still stops the request.
func (c *Client) Upload(ctx context.Context, rawURL, filePath string, fields map[string]string, progress func(float64), pacer Pacer) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	boundary, preamble, epilogue, err := multipartFraming(filepath.Base(filePath), fields)
	if err != nil {
		return nil, err
	}
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, err
	}
	if info.Size() < 0 {
		file.Close()
		return nil, errors.New("upload is too large")
	}
	body := &uploadBody{pre: preamble, file: file, post: epilogue}
	defer body.Close()
	total := int64(len(preamble)) + info.Size() + int64(len(epilogue))

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, rawURL, &progressReader{
		ctx:      ctx,
		r:        body,
		total:    total,
		progress: progress,
		pacer:    pacer,
	})
	if err != nil {
		return nil, err
	}
	req.ContentLength = total
	req.Header.Set("Content-Type", "multipart/form-data; boundary="+boundary)

	client := c.transfer()
	unlimited := *client
	unlimited.Timeout = 0
	client = &unlimited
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

// uploadBody is the multipart request body. pre and post are the framing;
// the file bytes are read from disk only as the request sends them.
type uploadBody struct {
	pre     []byte
	preOff  int
	file    *os.File
	fileEOF bool
	post    []byte
	postOff int
}

func (b *uploadBody) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	if b.preOff < len(b.pre) {
		n := copy(p, b.pre[b.preOff:])
		b.preOff += n
		return n, nil
	}
	if !b.fileEOF {
		n, err := b.file.Read(p)
		if n > 0 {
			// EOF alongside bytes must not end the body: the closing boundary
			// still has to be written.
			if err == io.EOF {
				b.fileEOF = true
				return n, nil
			}
			return n, err
		}
		if err == io.EOF {
			b.fileEOF = true
		} else if err != nil {
			return 0, err
		} else {
			return 0, nil
		}
	}
	if b.postOff < len(b.post) {
		n := copy(p, b.post[b.postOff:])
		b.postOff += n
		return n, nil
	}
	return 0, io.EOF
}

func (b *uploadBody) Close() error {
	if b.file == nil {
		return nil
	}
	err := b.file.Close()
	b.file = nil
	return err
}

// multipartFraming builds the bytes around the file. Those bytes are also what
// Content-Length counts, so the length cannot drift from the body.
func multipartFraming(fileName string, fields map[string]string) (boundary string, preamble, epilogue []byte, err error) {
	boundary = "Boundary-" + newID()
	var buf bytes.Buffer
	keys := make([]string, 0, len(fields))
	for key := range fields {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if err = writeField(&buf, boundary, key, fields[key]); err != nil {
			return "", nil, nil, err
		}
	}
	if _, err = fmt.Fprintf(&buf, "--%s\r\nContent-Disposition: form-data; name=\"file\"; filename=\"%s\"\r\nContent-Type: application/octet-stream\r\n\r\n", boundary, escapeDisp(fileName)); err != nil {
		return "", nil, nil, err
	}
	return boundary, buf.Bytes(), []byte(fmt.Sprintf("\r\n--%s--\r\n", boundary)), nil
}

func writeField(w io.Writer, boundary, key, value string) error {
	_, err := fmt.Fprintf(w, "--%s\r\nContent-Disposition: form-data; name=\"%s\"\r\n\r\n%s\r\n", boundary, escapeDisp(key), value)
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
