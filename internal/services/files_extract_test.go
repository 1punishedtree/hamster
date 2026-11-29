package services

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func writeTestZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	w := zip.NewWriter(f)
	for name, body := range files {
		fw, err := w.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := fw.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestExtractZipSingleTopFolder(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.zip")
	writeTestZip(t, src, map[string]string{"Photos/a.txt": "A", "Photos/sub/b.txt": "B"})
	dest, err := extractZip(src, dir, "Photos")
	if err != nil {
		t.Fatal(err)
	}
	if dest != filepath.Join(dir, "Photos") {
		t.Fatalf("dest = %q", dest)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "sub", "b.txt")); err != nil || string(data) != "B" {
		t.Fatalf("b.txt = %q, %v", data, err)
	}
}

func TestExtractZipMultipleTopLevelEntries(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.zip")
	writeTestZip(t, src, map[string]string{"a.txt": "A", "b.txt": "B"})
	dest, err := extractZip(src, dir, "Docs")
	if err != nil {
		t.Fatal(err)
	}
	if dest != filepath.Join(dir, "Docs") {
		t.Fatalf("dest = %q", dest)
	}
	if _, err := os.Stat(filepath.Join(dest, "a.txt")); err != nil {
		t.Fatal(err)
	}
}

func TestExtractZipRejectsPathEscape(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "evil.zip")
	writeTestZip(t, src, map[string]string{"../escape.txt": "x"})
	if _, err := extractZip(src, dir, "Evil"); err == nil {
		t.Fatal("expected error for path escape")
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(dir), "escape.txt")); err == nil {
		t.Fatal("file escaped extraction root")
	}
}

func TestIsFolderZip(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "in.zip")
	writeTestZip(t, src, map[string]string{"a.txt": "A"})
	if !isFolderZip("Photos", "Photos.zip", src) {
		t.Error("folder zip should be detected")
	}
	if isFolderZip("backup.zip", "backup.zip", src) {
		t.Error("a zip file on the NAS must stay a zip")
	}
	if isFolderZip("photo.jpg", "photo.jpg", src) {
		t.Error("non-zip name must not be treated as folder zip")
	}
}
