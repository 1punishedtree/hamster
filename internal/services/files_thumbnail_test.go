package services

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/15b883/hamster/internal/dsm"
)

func TestThumbnailReturnsDataURLForDSMThumb(t *testing.T) {
	payload := []byte{0xff, 0xd8, 0xff, 0xe0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("api") != "SYNO.FileStation.Download" {
			t.Errorf("api = %q, want SYNO.FileStation.Download", query.Get("api"))
		}
		if query.Get("method") != "download" || query.Get("mode") != "download" {
			t.Errorf("download method/mode = %q/%q, want download/download", query.Get("method"), query.Get("mode"))
		}
		var paths []string
		if err := json.Unmarshal([]byte(query.Get("path")), &paths); err != nil {
			t.Fatalf("decode download path: %v", err)
		}
		if len(paths) != 1 || paths[0] != "/home/Photos/photo.jpg" {
			t.Errorf("paths = %q, want one path /home/Photos/photo.jpg", paths)
		}
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	got, err := NewFiles(core).Thumbnail(context.Background(), "/home/Photos/photo.jpg")
	if err != nil {
		t.Fatal(err)
	}
	want := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(payload)
	if got != want {
		t.Fatalf("data URL = %q, want %q", got, want)
	}
}

func TestThumbnailRejectsNonImagePathWithoutNetworkCall(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	if _, err := NewFiles(core).Thumbnail(context.Background(), "/home/Photos/video.mov"); err == nil {
		t.Fatal("expected non-image path to be rejected")
	}
	if requests != 0 {
		t.Fatalf("received %d requests, want none", requests)
	}
}
