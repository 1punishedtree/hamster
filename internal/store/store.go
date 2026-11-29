package store

import "github.com/15b883/hamster/internal/dsm"

// SessionStore keeps the sid. A missing item is (nil, nil), not an error.
// A blob that cannot be decoded is an error and must not be deleted by Load.
type SessionStore interface {
	Load() (*dsm.Session, error)
	Save(*dsm.Session) error
	Clear() error
}

// ConnectionStore keeps the host, port, and certificate choice.
// Missing or undecodable settings are (nil, nil).
type ConnectionStore interface {
	Load() (*dsm.Config, error)
	Save(dsm.Config) error
	Clear() error
}

// LoginCredentialsStore keeps optional, server-scoped credentials in the OS credential vault.
type LoginCredentialsStore interface {
	Load(serverURL string) (*LoginCredentials, error)
	Save(serverURL, username, password string) error
	Clear() error
}

// LoginCredentials contains secrets and must only be stored in a secure local credential vault.
type LoginCredentials struct {
	ServerURL string `json:"serverURL"`
	Username  string `json:"username"`
	Password  string `json:"password"`
}
