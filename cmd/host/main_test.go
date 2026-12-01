package main

import (
	"net/url"
	"testing"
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