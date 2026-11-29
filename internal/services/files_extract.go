package services

import (
	"archive/zip"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// isFolderZip reports whether a download is the zip DSM builds for a folder:
// DSM names it *.zip while the selected item itself is not a .zip file, and the
// payload really is a zip archive.
func isFolderZip(original, headerName, tempPath string) bool {
	if !strings.EqualFold(filepath.Ext(headerName), ".zip") {
		return false
	}
	if strings.EqualFold(filepath.Ext(original), ".zip") {
		return false
	}
	reader, err := zip.OpenReader(tempPath)
	if err != nil {
		return false
	}
	_ = reader.Close()
	return true
}

// extractZip unpacks src into a staging folder under dir, then moves the result
// to dir/<name> (made unique). When the archive has a single top-level folder
// that folder is used as-is, so the folder name is not doubled.
func extractZip(src, dir, name string) (string, error) {
	stage, err := os.MkdirTemp(dir, ".hamster-extract-")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(stage)

	reader, err := zip.OpenReader(src)
	if err != nil {
		return "", err
	}
	defer reader.Close()

	for _, entry := range reader.File {
		if err := extractEntry(stage, entry); err != nil {
			return "", err
		}
	}

	source := stage
	children, err := os.ReadDir(stage)
	if err != nil {
		return "", err
	}
	if len(children) == 1 && children[0].IsDir() {
		source = filepath.Join(stage, children[0].Name())
		name = children[0].Name()
	}
	dest := uniquePath(dir, name)
	if err := os.Rename(source, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func extractEntry(root string, entry *zip.File) error {
	name := strings.ReplaceAll(entry.Name, "\\", "/")
	target := filepath.Join(root, filepath.FromSlash(name))
	rel, err := filepath.Rel(root, target)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return errors.New("illegal path in archive")
	}
	if entry.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
		return os.MkdirAll(target, 0o755)
	}
	if entry.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	in, err := entry.Open()
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
