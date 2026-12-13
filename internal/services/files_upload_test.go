package services

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/15b883/hamster/internal/dsm"
)

func TestUploadPathsSendsFolderTree(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "Album")
	if err := os.MkdirAll(filepath.Join(album, "empty", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(album, "note.txt"), []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	type op struct {
		api, path, name, force, filename string
	}
	var got []op
	files, _ := testFiles(t, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		item := op{api: query.Get("api")}
		switch item.api {
		case "SYNO.FileStation.CreateFolder":
			item.path = query.Get("folder_path")
			item.name = query.Get("name")
			item.force = query.Get("force_parent")
		case "SYNO.FileStation.Upload":
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				t.Errorf("ParseMultipartForm: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			item.path = r.FormValue("path")
			item.force = r.FormValue("create_parents")
			file, header, err := r.FormFile("file")
			if err != nil {
				t.Errorf("FormFile: %v", err)
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			defer file.Close()
			_, _ = io.Copy(io.Discard, file)
			item.filename = header.Filename
		default:
			t.Errorf("unexpected api %q", item.api)
		}
		mu.Lock()
		got = append(got, item)
		mu.Unlock()
		_, _ = w.Write([]byte(`{"success":true,"data":{}}`))
	})

	if err := files.UploadPaths(context.Background(), []string{album}, "/home"); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("ops = %+v, want create then upload", got)
	}
	if got[0].api != "SYNO.FileStation.CreateFolder" || got[0].path != `["/home/Album/empty"]` || got[0].name != `["nested"]` || got[0].force != "true" {
		t.Fatalf("create = %+v", got[0])
	}
	if got[1].api != "SYNO.FileStation.Upload" || got[1].path != "/home/Album" || got[1].filename != "note.txt" || got[1].force != "true" {
		t.Fatalf("upload = %+v", got[1])
	}
}

func TestUploadPathsIgnoresExistingEmptyFolder(t *testing.T) {
	root := t.TempDir()
	empty := filepath.Join(root, "Empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(root, "note.txt")
	if err := os.WriteFile(note, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}

	var uploads int
	files, _ := testFiles(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api") == "SYNO.FileStation.CreateFolder" {
			_, _ = w.Write([]byte(`{"success":false,"error":{"code":414}}`))
			return
		}
		uploads++
		_, _ = io.Copy(io.Discard, r.Body)
		_, _ = w.Write([]byte(`{"success":true,"data":{}}`))
	})
	if err := files.UploadPaths(context.Background(), []string{empty, note}, "/home"); err != nil {
		t.Fatal(err)
	}
	if uploads != 1 {
		t.Fatalf("uploads = %d, want the file after the existing folder", uploads)
	}
}

func TestCreateFolderRejectsRootAndBadNames(t *testing.T) {
	var requests int
	files, _ := testFiles(t, func(http.ResponseWriter, *http.Request) { requests++ })
	ctx := context.Background()
	for _, parent := range []string{"/", "", "home", "/home\x00"} {
		if err := files.CreateFolder(ctx, parent, "Photos"); err == nil {
			t.Errorf("parent %q was accepted", parent)
		}
	}
	for _, name := range []string{"", " ", ".", "..", "a/b", `a\b`, "a\x00b"} {
		if err := files.CreateFolder(ctx, "/home", name); err == nil {
			t.Errorf("name %q was accepted", name)
		}
	}
	if requests != 0 {
		t.Fatalf("received %d requests, want none", requests)
	}
}

func TestCreateFolderReportsExistingName(t *testing.T) {
	files, _ := testFiles(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api") != "SYNO.FileStation.CreateFolder" {
			t.Errorf("api = %q", r.URL.Query().Get("api"))
		}
		if r.URL.Query().Get("force_parent") != "false" {
			t.Errorf("force_parent = %q", r.URL.Query().Get("force_parent"))
		}
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":414}}`))
	})
	if err := files.CreateFolder(context.Background(), "/home", "Photos"); err == nil {
		t.Fatal("expected an existing folder to be reported")
	}
}

func testFiles(t *testing.T, handler http.HandlerFunc) (*Files, *httptest.Server) {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core := NewCore(nil, nil)
	core.config = cfg
	core.session = &dsm.Session{SID: "test-sid"}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}
	return NewFiles(core), server
}
