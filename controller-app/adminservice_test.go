package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/update"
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

func TestVerificarUpdateAdminRetornaAtualizacaoDisponivel(t *testing.T) {
	manifest := `{
		"app_name": "bip-admin",
		"version": "1.1.0",
		"channel": "stable",
		"platform": "windows",
		"arch": "amd64",
		"latest": {
			"version": "1.1.0",
			"url": "https://bip-connect.onrender.com/update/bip-admin-1.1.0.exe",
			"sha256": "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
			"size": 123456,
			"published_at": "2026-12-05T00:00:00Z",
			"mandatory": false,
			"changelog": "Melhorias de estabilidade"
		},
		"updated_at": "2026-12-05T00:00:00Z"
	}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("request = %s, want GET", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(manifest))
	}))
	defer server.Close()

	service := &AdminService{
		baseURL: server.URL,
		client:  server.Client(),
		updateClient: update.NovoClient("bip-admin", "1.0.0", "stable", server.URL),
	}

	info, err := service.VerificarUpdateAdmin()
	if err != nil {
		t.Fatalf("VerificarUpdateAdmin() error = %v", err)
	}
	if info == nil {
		t.Fatal("VerificarUpdateAdmin() retornou nil, esperava atualização disponível")
	}
	if info.Versao != "1.1.0" {
		t.Errorf("Versao = %q, want %q", info.Versao, "1.1.0")
	}
	if info.Tamanho != 123456 {
		t.Errorf("Tamanho = %d, want %d", info.Tamanho, 123456)
	}
}

func TestVerificarUpdateAdminSemAtualizacao(t *testing.T) {
	manifest := `{
		"app_name": "bip-admin",
		"version": "1.0.0",
		"channel": "stable",
		"platform": "windows",
		"arch": "amd64",
		"latest": {
			"version": "1.0.0",
			"url": "",
			"sha256": "",
			"size": 0,
			"published_at": "",
			"mandatory": false,
			"changelog": ""
		},
		"updated_at": "2026-12-05T00:00:00Z"
	}`
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(manifest))
	}))
	defer server.Close()

	service := &AdminService{
		baseURL: server.URL,
		client:  server.Client(),
		updateClient: update.NovoClient("bip-admin", "1.0.0", "stable", server.URL),
	}

	info, err := service.VerificarUpdateAdmin()
	if err != nil {
		t.Fatalf("VerificarUpdateAdmin() error = %v", err)
	}
	if info != nil {
		t.Errorf("VerificarUpdateAdmin() = %+v, want nil (sem atualização)", info)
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