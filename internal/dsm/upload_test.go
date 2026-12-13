package dsm

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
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

func TestUploadStreamsFileWithoutStagingASecondCopy(t *testing.T) {
	payload := append(bytes.Repeat([]byte("xyz"), 700000), 'Q')
	filePath := filepath.Join(t.TempDir(), `a"b.gguf`)
	if err := os.WriteFile(filePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	before := stagedUploadBodies(t)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Longer than the client timeout below. Upload must clear that timeout
		// or a large file dies while the body is still going out.
		time.Sleep(400 * time.Millisecond)
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("ReadAll: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.ContentLength != int64(len(raw)) {
			t.Errorf("ContentLength = %d, body = %d", r.ContentLength, len(raw))
		}
		if len(r.TransferEncoding) != 0 {
			t.Errorf("Transfer-Encoding = %v, want identity", r.TransferEncoding)
		}
		r.Body = io.NopCloser(bytes.NewReader(raw))
		if err := r.ParseMultipartForm(8 << 20); err != nil {
			t.Errorf("ParseMultipartForm: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			t.Errorf("FormFile: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		defer file.Close()
		if header.Filename != "a%22b.gguf" {
			t.Errorf("filename = %q", header.Filename)
		}
		got, err := io.ReadAll(file)
		if err != nil {
			t.Errorf("read file: %v", err)
		}
		if !bytes.Equal(got, payload) {
			t.Errorf("file = %d bytes, want %d", len(got), len(payload))
		}
		_, _ = io.WriteString(w, `{"success":true}`)
	}))
	defer server.Close()

	httpClient := server.Client()
	httpClient.Timeout = 200 * time.Millisecond
	client := &Client{Endpoint: server.URL, HTTP: httpClient}
	var last float64
	env, err := client.UploadFile(context.Background(), "test-sid", filePath, "/home/target", true, true, func(value float64) {
		last = value
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !env.Success {
		t.Fatalf("upload envelope = %+v, want success", env)
	}
	if last != 1 {
		t.Fatalf("progress = %v, want 1", last)
	}
	if after := stagedUploadBodies(t); after != before {
		t.Fatalf("staged upload bodies %d, want %d", after, before)
	}
}

func TestUploadBodyCrossesFramingInSmallReads(t *testing.T) {
	payload := []byte("0123456789")
	filePath := filepath.Join(t.TempDir(), "model.gguf")
	if err := os.WriteFile(filePath, payload, 0o600); err != nil {
		t.Fatal(err)
	}
	_, pre, post, err := multipartFraming("model.gguf", map[string]string{"path": "/home"})
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(filePath)
	if err != nil {
		t.Fatal(err)
	}
	body := &uploadBody{pre: pre, file: file, post: post}
	defer body.Close()

	var got []byte
	buf := make([]byte, 3)
	for {
		n, err := body.Read(buf)
		got = append(got, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	want := append(append(append([]byte{}, pre...), payload...), post...)
	if !bytes.Equal(got, want) {
		t.Fatalf("streamed %d bytes, want %d", len(got), len(want))
	}
	if !strings.Contains(string(got), "filename=\"model.gguf\"") {
		t.Fatal("file part header missing")
	}
}

func stagedUploadBodies(t *testing.T) int {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(os.TempDir(), "Boundary-*.body"))
	if err != nil {
		t.Fatal(err)
	}
	return len(matches)
}
