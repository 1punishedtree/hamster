package store

import (
	"encoding/json"
	"errors"

	"github.com/15b883/hamster/internal/dsm"
)

// ErrSecretNotFound is returned when no matching secret exists.
var ErrSecretNotFound = errors.New("secret not found in keychain")

const (
	keychainService = "Hamster"
	keychainAccount = "DSMSession"
)

// KeychainSession stores only the login sid in the macOS login keychain.
// Optional DSM credentials use a separate keychain item.
type KeychainSession struct {
	Service string
	Account string
}

func DefaultKeychain() *KeychainSession {
	return &KeychainSession{Service: keychainService, Account: keychainAccount}
}

func (k *KeychainSession) Load() (*dsm.Session, error) {
	raw, err := secGet(k.Service, k.Account)
	if err != nil {
		if errors.Is(err, ErrSecretNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var session dsm.Session
	if err := json.Unmarshal([]byte(raw), &session); err != nil {
		return nil, err
	}
	return &session, nil
}

func (k *KeychainSession) Save(session *dsm.Session) error {
	buf, err := json.Marshal(session)
	if err != nil {
		return err
	}
	return secSet(k.Service, k.Account, string(buf))
}

func (k *KeychainSession) Clear() error {
	return secDelete(k.Service, k.Account)
}
