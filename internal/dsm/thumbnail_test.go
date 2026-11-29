package dsm

import (
	"net/url"
	"testing"
)

func TestThumbnailURLBuildsDSMRequest(t *testing.T) {
	client := &Client{Endpoint: "https://nas.local/webapi/entry.cgi"}
	rawURL, err := client.ThumbnailURL("session-id", "/home/Photos/summer photo.jpg", "small")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatal(err)
	}
	query := parsed.Query()
	want := map[string]string{
		"api":     "SYNO.FileStation.Thumb",
		"version": "2",
		"method":  "get",
		"path":    "/home/Photos/summer photo.jpg",
		"size":    "small",
		"_sid":    "session-id",
	}
	for key, value := range want {
		if got := query.Get(key); got != value {
			t.Errorf("query[%q] = %q, want %q", key, got, value)
		}
	}
}

func TestThumbnailURLRejectsUnsupportedSize(t *testing.T) {
	client := &Client{Endpoint: "https://nas.local/webapi/entry.cgi"}
	if _, err := client.ThumbnailURL("session-id", "/home/Photos/photo.jpg", "huge"); err == nil {
		t.Fatal("expected unsupported thumbnail size to be rejected")
	}
}
