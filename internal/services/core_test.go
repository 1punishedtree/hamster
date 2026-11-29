package services

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/store"
)

func TestRestoreDropsMismatchedHost(t *testing.T) {
	sessions := &store.MemorySession{Value: &dsm.Session{SID: "abc", Account: "bob", ServerURL: "https://old.local:5001"}}
	connections := &store.MemoryConnection{Value: &dsm.Config{Host: "new.local", Port: 5001, HTTPS: true}}
	core := NewCore(sessions, connections)
	state := core.Restore(context.Background())
	if state.LoggedIn {
		t.Fatal("should not restore a different host")
	}
	if state.Error != "" {
		t.Fatalf("mismatch is silent, got %q", state.Error)
	}
	if !sessions.Cleared {
		t.Fatal("saved session should be deleted")
	}
}

func TestRestoreKeepsSecretOnNetworkError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer server.Close()
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	sessions := &store.MemorySession{Value: &dsm.Session{SID: "abc", Account: "bob", ServerURL: mustBase(cfg)}}
	core := NewCore(sessions, &store.MemoryConnection{Value: &cfg})
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}
	state := core.Restore(context.Background())
	if state.LoggedIn {
		t.Fatal("probe failed")
	}
	if state.Error != "读取登录信息失败" {
		t.Fatalf("error %q", state.Error)
	}
	if sessions.Cleared || sessions.Value == nil {
		t.Fatal("network failure must keep the secret")
	}
}

func TestRestoreExpiredClears(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":119}}`))
	}))
	defer server.Close()
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	sessions := &store.MemorySession{Value: &dsm.Session{SID: "abc", Account: "bob", ServerURL: mustBase(cfg)}}
	core := NewCore(sessions, &store.MemoryConnection{Value: &cfg})
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}
	state := core.Restore(context.Background())
	if state.Error != "登录已过期，请重新登录。" {
		t.Fatalf("error %q", state.Error)
	}
	if !sessions.Cleared {
		t.Fatal("expired sid should be cleared")
	}
}

func TestLoginUsesServer(t *testing.T) {
	var posted bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		posted = true
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":407}}`))
	}))
	defer server.Close()
	core := NewCore(&store.MemorySession{}, &store.MemoryConnection{})
	core.config = dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	core.client = &dsm.Client{Config: core.config, Endpoint: server.URL, HTTP: server.Client()}
	state := core.Login(context.Background(), "bob", "secret", Connection{
		Host: "nas.local", Port: 5001, HTTPS: true, Remember: false,
	})
	if !posted {
		t.Fatal("server was not called")
	}
	if state.LoggedIn || state.Error != "IP 被封锁（尝试次数过多）" {
		t.Fatalf("%+v", state)
	}
}

func TestRememberClearsConnection(t *testing.T) {
	connections := &store.MemoryConnection{Value: &dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}}
	core := NewCore(&store.MemorySession{}, connections)
	if !core.remember || core.config.Host != "nas.local" {
		t.Fatalf("remembered config not loaded: %+v", core.config)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":false,"error":{"code":400}}`))
	}))
	defer server.Close()
	core.client = &dsm.Client{Config: core.config, Endpoint: server.URL, HTTP: server.Client()}
	_ = core.Login(context.Background(), "a", "b", Connection{Host: "nas.local", Port: 5001, HTTPS: true, Remember: false})
	if connections.Value != nil {
		t.Fatal("remember off should clear the address")
	}
}

func TestLogoutClearsBeforeRequest(t *testing.T) {
	called := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called <- struct{}{}
		_, _ = w.Write([]byte(`{"success":true}`))
	}))
	defer server.Close()
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	sessions := &store.MemorySession{}
	core := NewCore(sessions, &store.MemoryConnection{Value: &cfg})
	core.session = &dsm.Session{SID: "abc", Account: "bob", ServerURL: mustBase(cfg)}
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}
	state := core.Logout(context.Background())
	if state.LoggedIn {
		t.Fatal("still logged in")
	}
	if !sessions.Cleared {
		t.Fatal("keychain not cleared")
	}
	select {
	case <-called:
	default:
		t.Fatal("logout request was not sent")
	}
}

func TestSaveFailureDoesNotLogIn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"sid":"xyz"}}`))
	}))
	defer server.Close()
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	sessions := &store.MemorySession{SaveErr: errors.New("full")}
	core := NewCore(sessions, &store.MemoryConnection{Value: &cfg})
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}
	state := core.Login(context.Background(), "bob", "secret", Connection{Host: "nas.local", Port: 5001, HTTPS: true})
	if state.LoggedIn || state.Error != "登录失败" {
		t.Fatalf("%+v", state)
	}
}

func mustBase(cfg dsm.Config) string {
	base, err := cfg.BaseURL()
	if err != nil {
		panic(err)
	}
	return base
}

func TestRestoreUnreachableIsSilentAndKeepsSecret(t *testing.T) {
	old := restoreRetryDelay
	restoreRetryDelay = time.Millisecond
	defer func() { restoreRetryDelay = old }()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	endpoint := server.URL
	server.Close() // nothing listens any more: connection refused
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	sessions := &store.MemorySession{Value: &dsm.Session{SID: "abc", Account: "bob", ServerURL: mustBase(cfg)}}
	core := NewCore(sessions, &store.MemoryConnection{Value: &cfg})
	core.client = &dsm.Client{Config: cfg, Endpoint: endpoint, HTTP: http.DefaultClient}
	state := core.Restore(context.Background())
	if state.LoggedIn {
		t.Fatal("unreachable NAS must not log in")
	}
	if state.Error != "" {
		t.Fatalf("unreachable is silent, got %q", state.Error)
	}
	if sessions.Cleared || sessions.Value == nil {
		t.Fatal("unreachable must keep the secret")
	}
}
