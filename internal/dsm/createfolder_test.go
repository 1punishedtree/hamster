package dsm

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCreateFolderUsesFileStationParameters(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("api") != "SYNO.FileStation.CreateFolder" || query.Get("version") != "2" || query.Get("method") != "create" {
			t.Errorf("query = %v", query)
		}
		if query.Get("_sid") != "test-sid" {
			t.Errorf("_sid = %q", query.Get("_sid"))
		}
		if query.Get("folder_path") != `["/home"]` {
			t.Errorf("folder_path = %q", query.Get("folder_path"))
		}
		if query.Get("name") != `["Photos"]` {
			t.Errorf("name = %q", query.Get("name"))
		}
		if query.Get("force_parent") != "true" {
			t.Errorf("force_parent = %q", query.Get("force_parent"))
		}
		_, _ = w.Write([]byte(`{"success":true,"data":{"folders":[{"path":"/home/Photos","name":"Photos","isdir":true}]}}`))
	}))
	defer server.Close()

	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	if err := client.CreateFolder(context.Background(), "test-sid", "/home", "Photos", true); err != nil {
		t.Fatal(err)
	}
}

func TestCreateFolderFailure(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":414}}`))
	}))
	defer server.Close()

	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	err := client.CreateFolder(context.Background(), "sid", "/home", "Photos", false)
	var op *OpError
	if !errors.As(err, &op) || op.Code != 414 {
		t.Fatalf("err = %v, want code 414", err)
	}
}
