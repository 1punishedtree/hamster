package store

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

// fileSecretStore keeps session and credential blobs on disk for systems
// without the macOS security CLI. The file is mode 0600 under the user
// config directory. It is not a keychain.
var fileSecretMu sync.Mutex

func secretFilePath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "Hamster", "secrets.json"), nil
}

func secretKey(service, account string) string {
	return service + "\n" + account
}

func loadSecretFile() (map[string]string, string, error) {
	path, err := secretFilePath()
	if err != nil {
		return nil, "", err
	}
	buf, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, path, nil
		}
		return nil, "", err
	}
	var items map[string]string
	if err := json.Unmarshal(buf, &items); err != nil {
		return nil, "", err
	}
	if items == nil {
		items = map[string]string{}
	}
	return items, path, nil
}

func saveSecretFile(path string, items map[string]string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	buf, err := json.Marshal(items)
	if err != nil {
		return err
	}
	return os.WriteFile(path, buf, 0o600)
}

func fileSecretGet(service, account string) (string, error) {
	fileSecretMu.Lock()
	defer fileSecretMu.Unlock()
	items, _, err := loadSecretFile()
	if err != nil {
		return "", err
	}
	value, ok := items[secretKey(service, account)]
	if !ok {
		return "", ErrSecretNotFound
	}
	return value, nil
}

func fileSecretSet(service, account, value string) error {
	fileSecretMu.Lock()
	defer fileSecretMu.Unlock()
	items, path, err := loadSecretFile()
	if err != nil {
		return err
	}
	items[secretKey(service, account)] = value
	return saveSecretFile(path, items)
}

func fileSecretDelete(service, account string) error {
	fileSecretMu.Lock()
	defer fileSecretMu.Unlock()
	items, path, err := loadSecretFile()
	if err != nil {
		return err
	}
	if _, ok := items[secretKey(service, account)]; !ok {
		return nil
	}
	delete(items, secretKey(service, account))
	return saveSecretFile(path, items)
}
