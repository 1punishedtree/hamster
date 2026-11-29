package store

import (
	"sync"

	"github.com/15b883/hamster/internal/dsm"
)

// MemorySession is an in-memory SessionStore for tests.
type MemorySession struct {
	mu       sync.Mutex
	Value    *dsm.Session
	LoadErr  error
	SaveErr  error
	ClearErr error
	Cleared  bool
}

func (m *MemorySession) Load() (*dsm.Session, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.LoadErr != nil {
		return nil, m.LoadErr
	}
	if m.Value == nil {
		return nil, nil
	}
	copy := *m.Value
	return &copy, nil
}

func (m *MemorySession) Save(session *dsm.Session) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.SaveErr != nil {
		return m.SaveErr
	}
	if session == nil {
		m.Value = nil
		return nil
	}
	copy := *session
	m.Value = &copy
	m.Cleared = false
	return nil
}

func (m *MemorySession) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Cleared = true
	m.Value = nil
	return m.ClearErr
}

// MemoryConnection is an in-memory ConnectionStore.
type MemoryConnection struct {
	mu    sync.Mutex
	Value *dsm.Config
}

func (m *MemoryConnection) Load() (*dsm.Config, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.Value == nil {
		return nil, nil
	}
	copy := *m.Value
	return &copy, nil
}

func (m *MemoryConnection) Save(cfg dsm.Config) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	copy := cfg
	m.Value = &copy
	return nil
}

func (m *MemoryConnection) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Value = nil
	return nil
}

// MemoryLoginCredentials is an in-memory LoginCredentialsStore for tests.
type MemoryLoginCredentials struct {
	mu       sync.Mutex
	Value    *LoginCredentials
	LoadErr  error
	SaveErr  error
	ClearErr error
	Cleared  bool
}

func (m *MemoryLoginCredentials) Load(serverURL string) (*LoginCredentials, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.LoadErr != nil {
		return nil, m.LoadErr
	}
	if m.Value == nil || (serverURL != "" && m.Value.ServerURL != serverURL) {
		return nil, nil
	}
	copy := *m.Value
	return &copy, nil
}

func (m *MemoryLoginCredentials) Save(serverURL, username, password string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.SaveErr != nil {
		return m.SaveErr
	}
	m.Value = &LoginCredentials{ServerURL: serverURL, Username: username, Password: password}
	m.Cleared = false
	return nil
}

func (m *MemoryLoginCredentials) Clear() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.Cleared = true
	m.Value = nil
	return m.ClearErr
}
