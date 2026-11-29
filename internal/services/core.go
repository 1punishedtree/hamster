package services

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/i18n"
	"github.com/15b883/hamster/internal/store"
)

// Connection is the login form. Remember is not part of the DSM config blob.
type Connection struct {
	Host                     string `json:"host"`
	Port                     int    `json:"port"`
	HTTPS                    bool   `json:"https"`
	TrustInvalidCertificates bool   `json:"trustInvalidCertificates"`
	Remember                 bool   `json:"remember"`
	RememberCredentials      bool   `json:"rememberCredentials"`
}

// State is what the shell reads after restore, login, and logout.
type State struct {
	LoggedIn   bool       `json:"loggedIn"`
	Account    string     `json:"account"`
	Error      string     `json:"error"`
	Warning    string     `json:"warning"`
	Busy       bool       `json:"busy"`
	Connection Connection `json:"connection"`
}

type SavedCredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
	Saved    bool   `json:"saved"`
	Error    string `json:"error"`
}

// Core is the session controller shared by every plugin service.
type Core struct {
	mu          sync.Mutex
	config      dsm.Config
	session     *dsm.Session
	client      *dsm.Client
	remember    bool
	busy        bool
	lastError   string
	lastWarning string
	sessions    store.SessionStore
	connections store.ConnectionStore
	credentials store.LoginCredentialsStore
	media       *mediaPreviewRegistry
}

// NewCore loads a remembered address and optional credential store.
func NewCore(sessions store.SessionStore, connections store.ConnectionStore, credentialStores ...store.LoginCredentialsStore) *Core {
	core := &Core{
		config:      dsm.Config{Host: "", Port: 5001, HTTPS: true},
		sessions:    sessions,
		connections: connections,
	}
	core.media = newMediaPreviewRegistry(core)
	if len(credentialStores) > 0 {
		core.credentials = credentialStores[0]
	}
	if connections != nil {
		if saved, err := connections.Load(); err == nil && saved != nil {
			core.config = *saved
			core.remember = true
		}
	}
	return core
}

// DefaultCore uses the macOS keychain for sessions and credentials, plus a local JSON file for connection settings.
func DefaultCore() *Core {
	return NewCore(store.DefaultKeychain(), store.DefaultConnection(), store.DefaultCredentials())
}

func (c *Core) snapshotLocked() State {
	state := State{
		Busy:    c.busy,
		Error:   c.lastError,
		Warning: c.lastWarning,
		Connection: Connection{
			Host:                     c.config.Host,
			Port:                     c.config.Port,
			HTTPS:                    c.config.HTTPS,
			TrustInvalidCertificates: c.config.TrustInvalidCertificates,
			Remember:                 c.remember,
		},
	}
	if c.session != nil {
		state.LoggedIn = true
		state.Account = c.session.Account
	}
	return state
}

func (c *Core) LoadCredentials() SavedCredentials {
	c.mu.Lock()
	credentials := c.credentials
	cfg := c.config
	c.mu.Unlock()
	if credentials == nil {
		return SavedCredentials{}
	}

	serverURL := ""
	if cfg.Host != "" {
		base, err := cfg.BaseURL()
		if err != nil {
			return SavedCredentials{Error: i18n.T("读取已保存凭据失败", "Could not read saved credentials")}
		}
		serverURL = base
	}
	saved, err := credentials.Load(serverURL)
	if err != nil {
		return SavedCredentials{Error: i18n.T("读取已保存凭据失败", "Could not read saved credentials")}
	}
	if saved == nil {
		return SavedCredentials{}
	}
	return SavedCredentials{Username: saved.Username, Password: saved.Password, Saved: true}
}

func (c *Core) ClearCredentials() error {
	c.mu.Lock()
	credentials := c.credentials
	c.mu.Unlock()
	if credentials == nil {
		return nil
	}
	return credentials.Clear()
}

func (c *Core) setConfigLocked(cfg dsm.Config) {
	old := c.config
	oldBase, oldErr := old.BaseURL()
	newBase, newErr := cfg.BaseURL()
	if oldErr != nil || newErr != nil || oldBase != newBase {
		c.session = nil
	}
	c.config = cfg
	if old != cfg {
		c.client = nil
	}
}

func (c *Core) clientLocked() *dsm.Client {
	if c.client == nil || c.client.Config != c.config {
		c.client = dsm.NewClient(c.config)
	}
	return c.client
}

func (c *Core) saveConnectionLocked() {
	if c.connections == nil {
		return
	}
	if c.remember {
		_ = c.connections.Save(c.config)
	} else {
		_ = c.connections.Clear()
	}
}

// restoreRetryDelay is the pause before Restore retries an unreachable NAS.
var restoreRetryDelay = time.Second

// isUnreachable reports a transport failure (no route, refused, timeout, DNS),
// as opposed to the NAS answering with an error.
func isUnreachable(err error) bool {
	if err == nil {
		return false
	}
	var netErr net.Error
	return errors.As(err, &netErr)
}

// Restore validates a saved sid. Network failures keep the secret.
func (c *Core) Restore(ctx context.Context) State {
	c.mu.Lock()
	if c.busy {
		state := c.snapshotLocked()
		c.mu.Unlock()
		return state
	}
	c.busy = true
	cfg := c.config
	client := c.clientLocked()
	c.mu.Unlock()

	saved, err := c.sessions.Load()

	c.mu.Lock()
	defer func() {
		c.busy = false
		c.mu.Unlock()
	}()
	if err != nil {
		c.lastError = i18n.T("读取登录信息失败", "Could not read sign-in info")
		return c.snapshotLocked()
	}
	if saved == nil {
		return c.snapshotLocked()
	}
	base, baseErr := cfg.BaseURL()
	if cfg.Host == "" || baseErr != nil || saved.ServerURL != base {
		_ = c.sessions.Clear()
		return c.snapshotLocked()
	}
	c.mu.Unlock()
	ok, callErr := client.Probe(ctx, saved.SID)
	if isUnreachable(callErr) {
		// Right after launch macOS may still be deciding on local network
		// access, so give the NAS one more try before giving up.
		select {
		case <-ctx.Done():
		case <-time.After(restoreRetryDelay):
			ok, callErr = client.Probe(ctx, saved.SID)
		}
	}
	c.mu.Lock()
	if c.config != cfg {
		return c.snapshotLocked()
	}
	if isUnreachable(callErr) {
		// The NAS cannot be reached: not an error in the saved session, so
		// keep the secret and stay quiet. The login form is still shown.
		return c.snapshotLocked()
	}
	if callErr != nil {
		c.lastError = i18n.T("读取登录信息失败", "Could not read sign-in info")
		return c.snapshotLocked()
	}
	if !ok {
		_ = c.sessions.Clear()
		c.lastError = i18n.T("登录已过期，请重新登录。", "Session expired. Please sign in again.")
		return c.snapshotLocked()
	}
	c.session = saved
	return c.snapshotLocked()
}

// Login applies the form, then signs in. A config edit during the request discards the result.
func (c *Core) Login(ctx context.Context, username, password string, form Connection) State {
	c.mu.Lock()
	if c.busy {
		state := c.snapshotLocked()
		c.mu.Unlock()
		return state
	}
	c.busy = true
	c.lastError = ""
	c.lastWarning = ""
	port := form.Port
	if port <= 0 {
		port = 5001
	}
	c.setConfigLocked(dsm.Config{
		Host:                     strings.TrimSpace(form.Host),
		Port:                     port,
		HTTPS:                    form.HTTPS,
		TrustInvalidCertificates: form.TrustInvalidCertificates,
	})
	c.remember = form.Remember
	c.saveConnectionLocked()
	cfg := c.config
	client := c.clientLocked()
	c.mu.Unlock()

	session, err := client.Login(ctx, username, password)

	c.mu.Lock()
	defer func() {
		c.busy = false
		c.mu.Unlock()
	}()
	if c.config != cfg {
		return c.snapshotLocked()
	}
	if err != nil {
		c.lastError = loginFailure(err)
		return c.snapshotLocked()
	}
	base, _ := cfg.BaseURL()
	session.ServerURL = base
	if err := c.sessions.Save(session); err != nil {
		c.lastError = i18n.T("登录失败", "Sign-in failed")
		return c.snapshotLocked()
	}
	c.session = session
	if c.credentials != nil {
		if form.RememberCredentials {
			if err := c.credentials.Save(base, username, password); err != nil {
				c.lastWarning = i18n.T("已登录，但未能将凭据保存到本机钥匙串。", "Signed in, but the credentials could not be saved to the Keychain.")
			}
		} else if err := c.credentials.Clear(); err != nil {
			c.lastWarning = i18n.T("已登录，但清除本机保存凭据失败。", "Signed in, but the saved credentials could not be cleared.")
		}
	}
	return c.snapshotLocked()
}

// Logout clears the local session first, then asks DSM to drop the sid.
func (c *Core) Logout(ctx context.Context) State {
	c.mu.Lock()
	if c.session == nil {
		state := c.snapshotLocked()
		c.mu.Unlock()
		return state
	}
	c.busy = true
	session := c.session
	c.session = nil
	client := c.clientLocked()
	if err := c.sessions.Clear(); err != nil {
		c.lastError = i18n.T("清除本机登录状态失败。", "Failed to clear saved session.")
	}
	c.mu.Unlock()

	client.Logout(ctx, session.SID)

	c.mu.Lock()
	c.busy = false
	state := c.snapshotLocked()
	c.mu.Unlock()
	return state
}

// API returns the live client and sid.
func (c *Core) API() (*dsm.Client, string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.session == nil {
		return nil, "", errors.New(i18n.T("未登录", "Not signed in"))
	}
	return c.clientLocked(), c.session.SID, nil
}

func (c *Core) State() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshotLocked()
}

func loginFailure(err error) string {
	var op *dsm.OpError
	if errors.As(err, &op) {
		return op.Message
	}
	var httpErr *dsm.HTTPError
	if errors.As(err, &httpErr) {
		return httpErr.Error()
	}
	return i18n.T("登录失败", "Sign-in failed")
}

func explain(err error, fallback string) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return err
	}
	var op *dsm.OpError
	if errors.As(err, &op) {
		return errors.New(op.Message)
	}
	var httpErr *dsm.HTTPError
	if errors.As(err, &httpErr) {
		return errors.New(httpErr.Error())
	}
	if fallback == "" {
		return err
	}
	return errors.New(fallback)
}
