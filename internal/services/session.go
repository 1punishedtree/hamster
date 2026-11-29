package services

import "context"

// Session is the login plugin's backend.
type Session struct {
	core *Core
}

func NewSession(core *Core) *Session { return &Session{core: core} }

func (s *Session) ServiceName() string { return "Session" }

// Restore tries the keychain sid once at startup.
func (s *Session) Restore(ctx context.Context) State { return s.core.Restore(ctx) }

// Login signs in and optionally saves credentials to the local keychain.
func (s *Session) Login(ctx context.Context, username, password string, form Connection) State {
	return s.core.Login(ctx, username, password, form)
}

// LoadCredentials returns credentials saved for the current connection.
func (s *Session) LoadCredentials() SavedCredentials { return s.core.LoadCredentials() }

// ClearCredentials removes remembered credentials without logging out.
func (s *Session) ClearCredentials() error { return s.core.ClearCredentials() }

// Logout drops the local session even if the NAS cannot be reached.
func (s *Session) Logout(ctx context.Context) State { return s.core.Logout(ctx) }

// Current is the in-memory session, with no network call.
func (s *Session) Current() State { return s.core.State() }
