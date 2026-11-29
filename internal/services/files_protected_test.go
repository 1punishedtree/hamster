package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/15b883/hamster/internal/dsm"
)

func TestIsProtectedPath(t *testing.T) {
	cases := map[string]bool{
		"/home":        true,
		"/homes":       true,
		"/home/":       true,
		"/homes/":      true,
		"/home/Photos": false,
		"/video":       false,
		"":             false,
	}
	for path, want := range cases {
		if got := isProtectedPath(path); got != want {
			t.Errorf("isProtectedPath(%q) = %v, want %v", path, got, want)
		}
	}
}

func TestDeleteRejectsProtectedPathWithoutNetworkCall(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	if err := NewFiles(core).Delete(context.Background(), []string{"/home"}); err == nil {
		t.Fatal("expected deleting /home to be rejected")
	}
	if requests != 0 {
		t.Fatalf("received %d requests, want none", requests)
	}
}

func TestMoveRejectsProtectedPathWithoutNetworkCall(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { requests++ }))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	if err := NewFiles(core).Move(context.Background(), []string{"/homes"}, "/video"); err == nil {
		t.Fatal("expected moving /homes to be rejected")
	}
	if requests != 0 {
		t.Fatalf("received %d requests, want none", requests)
	}
}
