package services

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/store"
)

func TestLoginStoresCredentialsWhenOptedIn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"sid":"new-sid","account":"nas-user"}}`))
	}))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	credentials := &store.MemoryLoginCredentials{}
	core := NewCore(&store.MemorySession{}, &store.MemoryConnection{}, credentials)
	core.config = cfg
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	state := core.Login(context.Background(), "nas-user", "local-secret", Connection{
		Host: "nas.local", Port: 5001, HTTPS: true, RememberCredentials: true,
	})
	if !state.LoggedIn {
		t.Fatalf("login failed: %+v", state)
	}

	saved, err := credentials.Load(mustBase(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if saved == nil || saved.Username != "nas-user" || saved.Password != "local-secret" {
		t.Fatalf("saved credentials = %+v, want the successful login credentials", saved)
	}
}

func TestLoginClearsCredentialsWhenOptedOut(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"success":true,"data":{"sid":"new-sid","account":"nas-user"}}`))
	}))
	defer server.Close()

	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	credentials := &store.MemoryLoginCredentials{}
	if err := credentials.Save(mustBase(cfg), "nas-user", "old-secret"); err != nil {
		t.Fatal(err)
	}
	core := NewCore(&store.MemorySession{}, &store.MemoryConnection{}, credentials)
	core.config = cfg
	core.client = &dsm.Client{Config: cfg, Endpoint: server.URL, HTTP: server.Client()}

	state := core.Login(context.Background(), "nas-user", "new-secret", Connection{
		Host: "nas.local", Port: 5001, HTTPS: true, RememberCredentials: false,
	})
	if !state.LoggedIn {
		t.Fatalf("login failed: %+v", state)
	}
	if !credentials.Cleared || credentials.Value != nil {
		t.Fatal("opting out should clear previously saved credentials")
	}
}

func TestLoadCredentialsScopesToRememberedServer(t *testing.T) {
	cfg := dsm.Config{Host: "nas.local", Port: 5001, HTTPS: true}
	credentials := &store.MemoryLoginCredentials{}
	if err := credentials.Save("https://other.local:5001", "other-user", "secret"); err != nil {
		t.Fatal(err)
	}
	core := NewCore(&store.MemorySession{}, &store.MemoryConnection{Value: &cfg}, credentials)

	if saved := core.LoadCredentials(); saved.Saved {
		t.Fatal("credentials for another server should not be returned")
	}
}
