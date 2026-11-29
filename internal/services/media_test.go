package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/15b883/hamster/internal/dsm"
)

func TestVideoPreviewStreamsDSMRangeThroughAssetHandler(t *testing.T) {
	payload := []byte("2345")
	var gotRange string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api") != "SYNO.FileStation.Download" {
			t.Errorf("api = %q, want SYNO.FileStation.Download", r.URL.Query().Get("api"))
		}
		if r.URL.Query().Get("_sid") != "test-sid" {
			t.Errorf("sid = %q, want test-sid", r.URL.Query().Get("_sid"))
		}
		gotRange = r.Header.Get("Range")
		w.Header().Set("Accept-Ranges", "bytes")
		w.Header().Set("Content-Range", "bytes 2-5/10")
		w.Header().Set("Content-Length", "4")
		w.WriteHeader(http.StatusPartialContent)
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	previewURL, err := NewFiles(core).VideoPreviewURL(context.Background(), "/home/Photos/clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(previewURL, "test-sid") {
		t.Fatalf("preview URL exposed the DSM session ID: %q", previewURL)
	}

	handler := AssetHandler(core, http.NotFoundHandler())
	req := httptest.NewRequest(http.MethodGet, previewURL, nil)
	req.Header.Set("Range", "bytes=2-5")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)

	if response.Code != http.StatusPartialContent {
		t.Fatalf("status = %d, want %d", response.Code, http.StatusPartialContent)
	}
	if gotRange != "bytes=2-5" {
		t.Errorf("upstream Range = %q, want bytes=2-5", gotRange)
	}
	if got := response.Header().Get("Content-Type"); got != "video/mp4" {
		t.Errorf("Content-Type = %q, want video/mp4", got)
	}
	if got := response.Header().Get("Content-Range"); got != "bytes 2-5/10" {
		t.Errorf("Content-Range = %q, want bytes 2-5/10", got)
	}
	if response.Body.String() != string(payload) {
		t.Errorf("body = %q, want %q", response.Body.String(), payload)
	}
}

func TestVideoPreviewRejectsUnsupportedType(t *testing.T) {
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}

	if _, err := NewFiles(core).VideoPreviewURL(context.Background(), "/home/Photos/document.pdf"); err == nil {
		t.Fatal("expected unsupported video type to be rejected")
	}
}
