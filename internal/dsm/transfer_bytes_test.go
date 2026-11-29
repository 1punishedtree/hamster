package dsm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestTransferPreservesHTTPClientTimeout(t *testing.T) {
	want := 37 * time.Second
	client := &Client{HTTP: &http.Client{Timeout: want}}
	if got := client.transfer().Timeout; got != want {
		t.Fatalf("transfer timeout = %v, want %v", got, want)
	}
}

func TestDownloadBytesReadsWithinLimit(t *testing.T) {
	payload := []byte("image bytes")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	client := &Client{HTTP: server.Client()}
	got, err := client.DownloadBytes(context.Background(), server.URL, int64(len(payload)))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(payload) {
		t.Fatalf("payload = %q, want %q", got, payload)
	}
}

func TestDownloadBytesRejectsOversizedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "12")
		_, _ = w.Write([]byte("large-payload"))
	}))
	defer server.Close()

	client := &Client{HTTP: server.Client()}
	_, err := client.DownloadBytes(context.Background(), server.URL, 5)
	if !errors.Is(err, ErrDownloadTooLarge) {
		t.Fatalf("error = %v, want ErrDownloadTooLarge", err)
	}
}

func TestDownloadBytesEnforcesLimitWithoutContentLength(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/octet-stream")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		_, _ = w.Write([]byte("large-payload"))
	}))
	defer server.Close()

	client := &Client{HTTP: server.Client()}
	_, err := client.DownloadBytes(context.Background(), server.URL, 5)
	if !errors.Is(err, ErrDownloadTooLarge) {
		t.Fatalf("error = %v, want ErrDownloadTooLarge", err)
	}
}
