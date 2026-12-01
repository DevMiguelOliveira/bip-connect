package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestGetSignalingURLUsesShortLivedTicket(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/ws-tickets" {
			t.Errorf("request = %s %s, want POST /ws-tickets", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer controller-secret" {
			t.Errorf("Authorization = %q, want controller bearer token", got)
		}
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode request body: %v", err)
		}
		if payload["controllerId"] != "admin-1234" || payload["hostId"] != "store-17" {
			t.Errorf("ticket request IDs = %v, want controller admin-1234 and host store-17", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"ticket":"single-use-ticket"}`))
	}))
	defer server.Close()

	service := &AdminService{
		baseURL:   server.URL,
		authToken: "controller-secret",
		client:    &http.Client{Timeout: time.Second},
	}
	result, err := service.GetSignalingURL("admin-1234", "store-17")
	if err != nil {
		t.Fatalf("GetSignalingURL() error = %v", err)
	}

	parsed, err := url.Parse(result)
	if err != nil {
		t.Fatalf("url.Parse() error = %v", err)
	}
	query := parsed.Query()
	if query.Get("ticket") != "single-use-ticket" || query.Get("token") != "" {
		t.Fatalf("WebSocket query contains unexpected credentials: %v", query)
	}
	if query.Get("id") != "admin-1234" || query.Get("role") != "controller" || query.Get("host_id") != "store-17" {
		t.Fatalf("WebSocket query is missing controller identity: %v", query)
	}
}

func TestListManagedHostsUsesControllerAuthorization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/managed-hosts" {
			t.Errorf("request = %s %s, want GET /managed-hosts", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer controller-secret" {
			t.Errorf("Authorization = %q, want controller bearer token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hosts":[{"id":"store-17","hostname":"cashier","status":"offline"}]}`))
	}))
	defer server.Close()

	service := &AdminService{baseURL: server.URL, authToken: "controller-secret", client: server.Client()}
	hosts, err := service.ListManagedHosts()
	if err != nil {
		t.Fatalf("ListManagedHosts() error = %v", err)
	}
	if len(hosts) != 1 || hosts[0].ID != "store-17" || hosts[0].Status != "offline" {
		t.Fatalf("ListManagedHosts() = %+v, want one offline host", hosts)
	}
}

func TestRevokeHostUsesControllerAuthorization(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete || r.URL.Path != "/managed-hosts/store-17" {
			t.Errorf("request = %s %s, want DELETE /managed-hosts/store-17", r.Method, r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer controller-secret" {
			t.Errorf("Authorization = %q, want controller bearer token", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"hostId":"store-17","status":"revoked"}`))
	}))
	defer server.Close()

	service := &AdminService{baseURL: server.URL, authToken: "controller-secret", client: server.Client()}
	if err := service.RevokeHost("store-17"); err != nil {
		t.Fatalf("RevokeHost() error = %v", err)
	}
}