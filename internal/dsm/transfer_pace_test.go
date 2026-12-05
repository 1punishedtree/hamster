package dsm

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"testing"
	"time"
)

type testPacer struct {
	mu       sync.Mutex
	paused   bool
	pauseCh  chan struct{}
	resumeCh chan struct{}
	waiting  chan struct{}
	onceWait sync.Once
}

func newTestPacer() *testPacer {
	return &testPacer{
		pauseCh:  make(chan struct{}),
		resumeCh: make(chan struct{}),
		waiting:  make(chan struct{}),
	}
}

func (p *testPacer) Paused() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.paused
}

func (p *testPacer) PauseSignal() <-chan struct{} {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.paused {
		ch := make(chan struct{})
		close(ch)
		return ch
	}
	return p.pauseCh
}

func (p *testPacer) Pause() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.paused {
		return
	}
	p.paused = true
	close(p.pauseCh)
}

func (p *testPacer) Resume() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.paused {
		return
	}
	p.paused = false
	close(p.resumeCh)
	p.resumeCh = make(chan struct{})
	p.pauseCh = make(chan struct{})
}

func (p *testPacer) Wait(ctx context.Context) error {
	for {
		p.mu.Lock()
		paused := p.paused
		resume := p.resumeCh
		p.mu.Unlock()
		if !paused {
			return ctx.Err()
		}
		p.onceWait.Do(func() { close(p.waiting) })
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-resume:
		}
	}
}

func TestDownloadWithoutPacerSavesBody(t *testing.T) {
	payload := []byte("plain-download")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Disposition", `attachment; filename="note.txt"`)
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	client := &Client{HTTP: server.Client()}
	temp, name, err := client.Download(context.Background(), server.URL, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer os.Remove(temp)
	if name != "note.txt" {
		t.Fatalf("filename = %q", name)
	}
	got, err := os.ReadFile(temp)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("body = %q", got)
	}
}

func TestDownloadPausesAndResumesWithRange(t *testing.T) {
	payload := []byte("abcdefghij")
	stop := make(chan struct{})
	defer close(stop)
	saved := make(chan struct{})
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") == "bytes=4-" {
			w.Header().Set("Content-Range", "bytes 4-9/10")
			w.Header().Set("Content-Length", "6")
			w.WriteHeader(http.StatusPartialContent)
			_, _ = w.Write(payload[4:])
			return
		}
		w.Header().Set("Content-Length", "10")
		w.Header().Set("Content-Disposition", `attachment; filename="pic.bin"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(payload[:4])
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	defer server.Close()

	pacer := newTestPacer()
	client := &Client{HTTP: server.Client()}
	type result struct {
		temp, name string
		err        error
	}
	done := make(chan result, 1)
	go func() {
		temp, name, err := client.Download(context.Background(), server.URL, func(value float64) {
			if value > 0 {
				once.Do(func() { close(saved) })
			}
		}, pacer)
		done <- result{temp, name, err}
	}()

	select {
	case <-saved:
	case <-time.After(3 * time.Second):
		t.Fatal("first bytes never arrived")
	}
	pacer.Pause()
	select {
	case <-pacer.waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not pause")
	}
	pacer.Resume()

	var got result
	select {
	case got = <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not finish")
	}
	if got.err != nil {
		t.Fatal(got.err)
	}
	defer os.Remove(got.temp)
	if got.name != "pic.bin" {
		t.Fatalf("filename = %q", got.name)
	}
	body, err := os.ReadFile(got.temp)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != string(payload) {
		t.Fatalf("body = %q, want %q", body, payload)
	}
}

func TestDownloadCancelWhilePausedRemovesTempFile(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	saved := make(chan struct{})
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "8")
		w.WriteHeader(http.StatusOK)
		_, _ = io.WriteString(w, "abcd")
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	defer server.Close()

	pacer := newTestPacer()
	ctx, cancel := context.WithCancel(context.Background())
	client := &Client{HTTP: server.Client()}
	done := make(chan error, 1)
	go func() {
		temp, _, err := client.Download(ctx, server.URL, func(value float64) {
			if value > 0 {
				once.Do(func() { close(saved) })
			}
		}, pacer)
		if temp != "" {
			if _, statErr := os.Stat(temp); !errors.Is(statErr, os.ErrNotExist) {
				err = errors.New("temp file was kept: " + temp)
				os.Remove(temp)
			}
		}
		done <- err
	}()

	select {
	case <-saved:
	case <-time.After(3 * time.Second):
		t.Fatal("first bytes never arrived")
	}
	pacer.Pause()
	select {
	case <-pacer.waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not pause")
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not stop the download")
	}
}

func TestDownloadResumeIgnoresRangeAndRestarts(t *testing.T) {
	payload := []byte("0123456789")
	stop := make(chan struct{})
	defer close(stop)
	saved := make(chan struct{})
	var once sync.Once
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "10")
		w.WriteHeader(http.StatusOK)
		if r.Header.Get("Range") == "" {
			_, _ = w.Write(payload[:3])
			w.(http.Flusher).Flush()
			select {
			case <-r.Context().Done():
			case <-stop:
			}
			return
		}
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	pacer := newTestPacer()
	client := &Client{HTTP: server.Client()}
	done := make(chan struct {
		temp string
		err  error
	}, 1)
	go func() {
		temp, _, err := client.Download(context.Background(), server.URL, func(value float64) {
			if value > 0 {
				once.Do(func() { close(saved) })
			}
		}, pacer)
		done <- struct {
			temp string
			err  error
		}{temp, err}
	}()
	select {
	case <-saved:
	case <-time.After(3 * time.Second):
		t.Fatal("first bytes never arrived")
	}
	pacer.Pause()
	select {
	case <-pacer.waiting:
	case <-time.After(3 * time.Second):
		t.Fatal("download did not pause")
	}
	pacer.Resume()
	select {
	case got := <-done:
		if got.err != nil {
			t.Fatal(got.err)
		}
		defer os.Remove(got.temp)
		body, err := os.ReadFile(got.temp)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != string(payload) {
			t.Fatalf("body = %q, want %q", body, payload)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("download did not finish")
	}
}
