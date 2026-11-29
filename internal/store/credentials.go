package store

import (
	"encoding/json"
	"errors"
)

const loginCredentialsAccount = "DSMLoginCredentials"

// KeychainCredentials stores opt-in DSM credentials in the local macOS login keychain.
type KeychainCredentials struct {
	Service string
	Account string
}

func DefaultCredentials() *KeychainCredentials {
	return &KeychainCredentials{Service: keychainService, Account: loginCredentialsAccount}
}

func (k *KeychainCredentials) Load(serverURL string) (*LoginCredentials, error) {
	raw, err := secGet(k.Service, k.Account)
	if err != nil {
		if errors.Is(err, ErrSecretNotFound) {
			return nil, nil
		}
		return nil, err
	}
	var credentials LoginCredentials
	if err := json.Unmarshal([]byte(raw), &credentials); err != nil {
		return nil, err
	}
	if serverURL != "" && credentials.ServerURL != serverURL {
		return nil, nil
	}
	return &credentials, nil
}

func (k *KeychainCredentials) Save(serverURL, username, password string) error {
	credentials := LoginCredentials{
		ServerURL: serverURL,
		Username:  username,
		Password:  password,
	}
	data, err := json.Marshal(credentials)
	if err != nil {
		return err
	}
	return secSet(k.Service, k.Account, string(data))
}

func (k *KeychainCredentials) Clear() error {
	return secDelete(k.Service, k.Account)
}
