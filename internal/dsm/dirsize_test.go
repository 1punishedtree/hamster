package dsm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestDirSizePollsUntilFinished(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	statusCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("api") != "SYNO.FileStation.DirSize" {
			t.Errorf("api = %q", query.Get("api"))
		}
		mu.Lock()
		defer mu.Unlock()
		method := query.Get("method")
		methods = append(methods, method)
		switch method {
		case "start":
			_, _ = w.Write([]byte(`{"success":true,"data":{"taskid":"t1"}}`))
		case "status":
			statusCalls++
			if statusCalls < 2 {
				_, _ = w.Write([]byte(`{"success":true,"data":{"finished":false,"total_size":10}}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"finished":true,"total_size":4096}}`))
		default:
			_, _ = w.Write([]byte(`{"success":true}`))
		}
	}))
	defer server.Close()

	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	size, err := client.DirSize(context.Background(), "sid", "/home/Photos")
	if err != nil {
		t.Fatal(err)
	}
	if size != 4096 {
		t.Fatalf("size = %d, want 4096", size)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(methods) < 4 || methods[0] != "start" || methods[len(methods)-1] != "stop" {
		t.Fatalf("methods = %v, want start, status..., stop", methods)
	}
}

func TestDirSizeStartFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":408}}`))
	}))
	defer server.Close()
	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	if _, err := client.DirSize(context.Background(), "sid", "/nope"); err == nil {
		t.Fatal("expected error")
	}
}
