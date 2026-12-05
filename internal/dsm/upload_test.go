package dsm

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestUploadFileUsesFileStationV2ParametersAndPreservesFile(t *testing.T) {
	payload := []byte("original file bytes\n")
	filePath := filepath.Join(t.TempDir(), "probe.txt")
	if err := os.WriteFile(filePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if query.Get("api") != "SYNO.FileStation.Upload" || query.Get("version") != "2" || query.Get("method") != "upload" {
			t.Errorf("upload query = %v", query)
		}
		if query.Get("_sid") != "test-sid" {
			t.Errorf("_sid = %q, want test-sid", query.Get("_sid"))
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if got := r.FormValue("path"); got != "/home/target" {
			t.Errorf("path = %q, want /home/target", got)
		}
		if got := r.FormValue("dest_folder_path"); got != "" {
			t.Errorf("unexpected dest_folder_path = %q", got)
		}
		if got := r.FormValue("overwrite"); got != "true" {
			t.Errorf("overwrite = %q, want true", got)
		}
		if got := r.FormValue("create_parents"); got != "true" {
			t.Errorf("create_parents = %q, want true", got)
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("FormFile(file): %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		if header.Filename != "probe.txt" {
			t.Errorf("filename = %q, want probe.txt", header.Filename)
		}
		got, err := io.ReadAll(file)
		if err != nil {
			t.Errorf("ReadAll(file): %v", err)
		}
		if string(got) != string(payload) {
			t.Errorf("file payload = %q, want %q", got, payload)
		}
		_, _ = io.WriteString(w, `{"success":true,"data":{}}`)
	}))
	defer server.Close()

	client := &Client{Endpoint: server.URL, HTTP: server.Client()}
	env, err := client.UploadFile(context.Background(), "test-sid", filePath, "/home/target", true, true, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !env.Success {
		t.Fatalf("upload envelope = %+v, want success", env)
	}
}
