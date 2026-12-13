package services

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPlanUploadFile(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "note.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	plan, err := planUploads([]string{file}, "/home/")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.dirs) != 0 || len(plan.files) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	got := plan.files[0]
	if got.local != file || got.dest != "/home" || got.display != "note.txt" {
		t.Fatalf("file = %+v", got)
	}
}

func TestPlanUploadFolderKeepsLayoutAndEmptyDirs(t *testing.T) {
	root := t.TempDir()
	album := filepath.Join(root, "Album")
	if err := os.MkdirAll(filepath.Join(album, "empty", "nested"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(album, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	note := filepath.Join(album, "note.txt")
	photo := filepath.Join(album, "sub", "a.jpg")
	if err := os.WriteFile(note, []byte("hi"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(photo, []byte("img"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(note, filepath.Join(album, "link.txt")); err != nil {
		t.Fatal(err)
	}

	plan, err := planUploads([]string{album}, "/home")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.files) != 2 {
		t.Fatalf("files = %+v, want note.txt and a.jpg", plan.files)
	}
	if plan.files[0].local != note || plan.files[0].dest != "/home/Album" || plan.files[0].display != "Album/note.txt" {
		t.Fatalf("first file = %+v", plan.files[0])
	}
	if plan.files[1].local != photo || plan.files[1].dest != "/home/Album/sub" || plan.files[1].display != "Album/sub/a.jpg" {
		t.Fatalf("second file = %+v", plan.files[1])
	}
	if len(plan.dirs) != 1 {
		t.Fatalf("dirs = %+v, want the empty nested folder", plan.dirs)
	}
	dir := plan.dirs[0]
	if dir.parent != "/home/Album/empty" || dir.name != "nested" || dir.display != "Album/empty/nested" {
		t.Fatalf("dir = %+v", dir)
	}
}

func TestPlanUploadEmptyFolder(t *testing.T) {
	root := t.TempDir()
	empty := filepath.Join(root, "Empty")
	if err := os.Mkdir(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	plan, err := planUploads([]string{empty}, "/home/Photos")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.files) != 0 || len(plan.dirs) != 1 {
		t.Fatalf("plan = %+v", plan)
	}
	dir := plan.dirs[0]
	if dir.parent != "/home/Photos" || dir.name != "Empty" || dir.display != "Empty" {
		t.Fatalf("dir = %+v", dir)
	}
}

func TestPlanUploadSymlinkFolderUsesLinkName(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "Real")
	if err := os.MkdirAll(filepath.Join(real, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(real, "sub", "a.txt")
	if err := os.WriteFile(file, []byte("a"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "Link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	plan, err := planUploads([]string{link}, "/home")
	if err != nil {
		t.Fatal(err)
	}
	if len(plan.files) != 1 || len(plan.dirs) != 0 {
		t.Fatalf("plan = %+v", plan)
	}
	got := plan.files[0]
	if got.dest != "/home/Link/sub" || got.display != "Link/sub/a.txt" {
		t.Fatalf("file = %+v", got)
	}
}

func TestPlanUploadRejectsDevice(t *testing.T) {
	if _, err := os.Stat("/dev/null"); err != nil {
		t.Skip("/dev/null is not available")
	}
	if _, err := planUploads([]string{"/dev/null"}, "/home"); err != errNotFileOrFolder {
		t.Fatalf("err = %v, want not a file or folder", err)
	}
}

func TestValidRelAndFolderName(t *testing.T) {
	if !validRel(".") || !validRel("a/b") {
		t.Fatal("expected safe relative paths to pass")
	}
	for _, rel := range []string{"", "../x", "a/../b", "/abs", `a\b`, "a//b", "./../x"} {
		if validRel(rel) {
			t.Errorf("validRel(%q) = true", rel)
		}
	}
	if !validFolderName("  Photos  ") || !validFolderName("新建文件夹") {
		t.Fatal("expected ordinary names to pass")
	}
	for _, name := range []string{"", " ", ".", "..", "a/b", `a\b`, "a\x00b"} {
		if validFolderName(name) {
			t.Errorf("validFolderName(%q) = true", name)
		}
	}
}
