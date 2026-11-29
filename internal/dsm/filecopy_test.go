package dsm

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

func TestMoveFilesPollsUntilFinished(t *testing.T) {
	var mu sync.Mutex
	var methods []string
	statusCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("api") != "SYNO.FileStation.CopyMove" {
			t.Errorf("api = %q", query.Get("api"))
		}
		mu.Lock()
		defer mu.Unlock()
		method := query.Get("method")
		methods = append(methods, method)
		switch method {
		case "start":
			if query.Get("dest_folder_path") != "/home/dest" {
				t.Errorf("dest_folder_path = %q", query.Get("dest_folder_path"))
			}
			if query.Get("remove_src") != "true" {
				t.Errorf("remove_src = %q", query.Get("remove_src"))
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"taskid":"t1"}}`))
		case "status":
			statusCalls++
			if statusCalls < 2 {
				_, _ = w.Write([]byte(`{"success":true,"data":{"finished":false}}`))
				return
			}
			_, _ = w.Write([]byte(`{"success":true,"data":{"finished":true}}`))
		default:
			_, _ = w.Write([]byte(`{"success":true}`))
		}
	}))
	defer server.Close()

	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	err := client.MoveFiles(context.Background(), "sid", []string{"/home/Photos/a.jpg"}, "/home/dest")
	if err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(methods) < 3 || methods[0] != "start" || methods[len(methods)-1] != "stop" {
		t.Fatalf("methods = %v, want start, status..., stop", methods)
	}
}

func TestMoveFilesStartFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":408}}`))
	}))
	defer server.Close()
	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	if err := client.MoveFiles(context.Background(), "sid", []string{"/nope"}, "/dest"); err == nil {
		t.Fatal("expected error")
	}
}
