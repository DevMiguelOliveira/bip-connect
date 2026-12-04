package main

import (
	"context"
	"errors"
	"net/url"
	"os"
	"testing"

	"github.com/DevMiguelOliveira/bip-connect/pkg/hostidentity"
)

func TestDeriveICEServersURLIncludesHostID(t *testing.T) {
	endpoint := deriveICEServersURL("wss://signal.example/ws", "store-17")
	parsed, err := url.Parse(endpoint)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	if parsed.Scheme != "https" || parsed.Path != "/ice-servers" {
		t.Fatalf("endpoint = %q, want HTTPS /ice-servers", endpoint)
	}
	if got := parsed.Query().Get("host_id"); got != "store-17" {
		t.Fatalf("host_id = %q, want %q", got, "store-17")
	}
}

func TestReenrollHostUsesSavedHostID(t *testing.T) {
	existing := hostidentity.Identity{HostID: "store-17", Token: "old-token"}
	expected := hostidentity.Identity{HostID: "store-17", Token: "new-token"}
	var gotHostID string
	registrar := func(_ context.Context, _ string, code string, _ string, hostID string) (hostidentity.Identity, error) {
		if code != "one-time-code" {
			t.Fatalf("enrollment code = %q, want %q", code, "one-time-code")
		}
		gotHostID = hostID
		return expected, nil
	}

	got, err := reenrollHost(context.Background(), "wss://signal.example/ws", " one-time-code ", "host", "", existing, nil, registrar)
	if err != nil {
		t.Fatalf("reenrollHost() error = %v", err)
	}
	if gotHostID != existing.HostID {
		t.Fatalf("expected host ID = %q, want %q", gotHostID, existing.HostID)
	}
	if got != expected {
		t.Fatalf("identity = %#v, want %#v", got, expected)
	}
}

func TestReenrollHostRequiresCode(t *testing.T) {
	called := false
	registrar := func(context.Context, string, string, string, string) (hostidentity.Identity, error) {
		called = true
		return hostidentity.Identity{}, nil
	}

	_, err := reenrollHost(context.Background(), "wss://signal.example/ws", " ", "host", "", hostidentity.Identity{}, os.ErrNotExist, registrar)
	if err == nil {
		t.Fatal("reenrollHost() error = nil, want missing enrollment code error")
	}
	if called {
		t.Fatal("registrar was called without an enrollment code")
	}
}

func TestReenrollHostRejectsDifferentHostID(t *testing.T) {
	called := false
	registrar := func(context.Context, string, string, string, string) (hostidentity.Identity, error) {
		called = true
		return hostidentity.Identity{}, nil
	}
	existing := hostidentity.Identity{HostID: "store-17", Token: "old-token"}

	_, err := reenrollHost(context.Background(), "wss://signal.example/ws", "one-time-code", "host", "store-18", existing, nil, registrar)
	if err == nil {
		t.Fatal("reenrollHost() error = nil, want host ID mismatch error")
	}
	if called {
		t.Fatal("registrar was called with a different host ID")
	}
}

func TestReenrollHostRejectsUnreadableSavedIdentity(t *testing.T) {
	called := false
	registrar := func(context.Context, string, string, string, string) (hostidentity.Identity, error) {
		called = true
		return hostidentity.Identity{}, nil
	}

	_, err := reenrollHost(context.Background(), "wss://signal.example/ws", "one-time-code", "host", "", hostidentity.Identity{}, errors.New("DPAPI failure"), registrar)
	if err == nil {
		t.Fatal("reenrollHost() error = nil, want identity loading error")
	}
	if called {
		t.Fatal("registrar was called despite an unreadable saved identity")
	}
}
