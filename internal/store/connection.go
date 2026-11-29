package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"github.com/15b883/hamster/internal/dsm"
)

// FileConnection stores DSMConfig JSON under the user's config directory.
// It replaces the Swift UserDefaults key Hamster.ConnectionSettings.
type FileConnection struct {
	Path string
}

// DefaultConnection is ~/Library/Application Support/Hamster/connection.json on macOS.
func DefaultConnection() *FileConnection {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return &FileConnection{Path: filepath.Join(dir, "Hamster", "connection.json")}
}

func (f *FileConnection) Load() (*dsm.Config, error) {
	buf, err := os.ReadFile(f.Path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, nil
	}
	var cfg dsm.Config
	if err := json.Unmarshal(buf, &cfg); err != nil {
		return nil, nil
	}
	return &cfg, nil
}

func (f *FileConnection) Save(cfg dsm.Config) error {
	if err := os.MkdirAll(filepath.Dir(f.Path), 0o700); err != nil {
		return err
	}
	buf, err := json.Marshal(cfg)
	if err != nil {
		return nil
	}
	return os.WriteFile(f.Path, buf, 0o600)
}

func (f *FileConnection) Clear() error {
	err := os.Remove(f.Path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
