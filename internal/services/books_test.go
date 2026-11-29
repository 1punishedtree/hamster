package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/15b883/hamster/internal/dsm"
)

func newBookTestCore(serverURL string, client *http.Client) *Core {
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: serverURL, HTTP: client}
	return core
}

func TestBookPreviewStreamsWithBookMIMEAndHidesSession(t *testing.T) {
	cases := map[string]string{
		"/home/Books/a.epub": "application/epub+zip",
		"/home/Books/a.PDF":  "application/pdf",
		"/home/Books/a.mobi": "application/x-mobipocket-ebook",
		"/home/Books/a.azw3": "application/vnd.amazon.ebook",
		"/home/Books/a.txt":  "text/plain; charset=utf-8",
	}
	payload := []byte("book-bytes")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("_sid") != "test-sid" {
			t.Errorf("sid = %q, want test-sid", r.URL.Query().Get("_sid"))
		}
		w.Header().Set("Content-Length", "10")
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	core := newBookTestCore(server.URL, server.Client())
	handler := AssetHandler(core, http.NotFoundHandler())
	for path, wantMIME := range cases {
		previewURL, err := NewFiles(core).BookPreviewURL(context.Background(), path)
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		if strings.Contains(previewURL, "test-sid") {
			t.Fatalf("%s: preview URL exposed the DSM session ID: %q", path, previewURL)
		}
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, previewURL, nil))
		if response.Code != http.StatusOK {
			t.Fatalf("%s: status = %d, want 200", path, response.Code)
		}
		if got := response.Header().Get("Content-Type"); got != wantMIME {
			t.Errorf("%s: Content-Type = %q, want %q", path, got, wantMIME)
		}
		if response.Body.String() != string(payload) {
			t.Errorf("%s: body = %q, want %q", path, response.Body.String(), payload)
		}
	}
}

func TestBookPreviewRejectsBadInput(t *testing.T) {
	core := newBookTestCore("http://127.0.0.1:1", http.DefaultClient)
	files := NewFiles(core)
	for _, path := range []string{"", "relative.epub", "/home/Books/a.docx", "/home/Books/a.epub\x00.txt"} {
		if _, err := files.BookPreviewURL(context.Background(), path); err == nil {
			t.Errorf("path %q: expected an error", path)
		}
	}
}
