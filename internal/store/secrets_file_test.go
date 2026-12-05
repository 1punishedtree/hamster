package store

import (
	"os"
	"testing"
)

func TestFileSecretRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("HOME", dir)

	if _, err := fileSecretGet("Hamster", "missing"); err != ErrSecretNotFound {
		t.Fatalf("missing get = %v", err)
	}
	if err := fileSecretSet("Hamster", "DSMSession", "sid"); err != nil {
		t.Fatal(err)
	}
	got, err := fileSecretGet("Hamster", "DSMSession")
	if err != nil {
		t.Fatal(err)
	}
	if got != "sid" {
		t.Fatalf("get = %q", got)
	}
	if err := fileSecretDelete("Hamster", "DSMSession"); err != nil {
		t.Fatal(err)
	}
	if _, err := fileSecretGet("Hamster", "DSMSession"); err != ErrSecretNotFound {
		t.Fatalf("deleted get = %v", err)
	}
	path, err := secretFilePath()
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
}
