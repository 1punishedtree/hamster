package services

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/15b883/hamster/internal/dsm"
)

func TestPreviewImageReturnsDataURLForPhoto(t *testing.T) {
	payload := []byte("jpeg test payload")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("api") != "SYNO.FileStation.Download" {
			t.Errorf("api = %q, want SYNO.FileStation.Download", query.Get("api"))
		}
		if query.Get("_sid") != "test-sid" {
			t.Errorf("sid = %q, want test-sid", query.Get("_sid"))
		}
		if !strings.Contains(query.Get("path"), "/home/Photos/summer.JPG") {
			t.Errorf("path = %q, want the selected photo path", query.Get("path"))
		}
		_, _ = w.Write(payload)
	}))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	got, err := NewFiles(core).PreviewImage(context.Background(), "/home/Photos/summer.JPG")
	if err != nil {
		t.Fatal(err)
	}
	want := "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(payload)
	if got != want {
		t.Fatalf("data URL = %q, want %q", got, want)
	}
}

func TestPreviewImageRejectsUnsupportedTypeBeforeNetworkCall(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++
	}))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	if _, err := NewFiles(core).PreviewImage(context.Background(), "/home/Photos/vector.svg"); err == nil {
		t.Fatal("expected SVG preview to be rejected")
	}
	if requests != 0 {
		t.Fatalf("received %d requests, want none", requests)
	}
}
