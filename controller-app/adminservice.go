package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

const defaultBackendURL = "https://bip-connect-signal.bipconnect.workers.dev"

// HostInfo representa um agente Bip Connect Host conectado ao servidor de sinalização.
type HostInfo struct {
	ID          string `json:"id"`
	Hostname    string `json:"hostname"`
	ConnectedAt string `json:"connectedAt"`
	Status      string `json:"status"`
}

// AuditLog representa um registro persistido na tabela audit_logs do Worker.
type AuditLog struct {
	SessionID    string `json:"session_id"`
	ControllerID string `json:"controller_id"`
	HostID       string `json:"host_id"`
	StartedAt    string `json:"started_at"`
	EndedAt      string `json:"ended_at"`
}

// ICEServerDTO representa um servidor STUN/TURN retornado por /ice-servers.
type ICEServerDTO struct {
	URLs       []string `json:"urls"`
	Username   string   `json:"username,omitempty"`
	Credential string   `json:"credential,omitempty"`
}

// AdminConfig expõe configurações não sensíveis necessárias ao frontend.
type AdminConfig struct {
	BackendURL string `json:"backendUrl"`
	HasToken   bool   `json:"hasToken"`
}

// AdminService centraliza chamadas autenticadas ao backend de sinalização e auditoria.
type AdminService struct {
	baseURL   string
	authToken string
	client    *http.Client
}

// NewAdminService inicializa o serviço lendo variáveis de ambiente do sistema operacional.
func NewAdminService() *AdminService {
	baseURL := strings.TrimRight(os.Getenv("BIP_SIGNAL_HTTP_URL"), "/")
	if baseURL == "" {
		baseURL = defaultBackendURL
	}
	return &AdminService{
		baseURL:   baseURL,
		authToken: os.Getenv("BIP_AUTH_TOKEN"),
		client:    &http.Client{Timeout: 8 * time.Second},
	}
}

// GetConfig retorna a URL base ativa e indica se BIP_AUTH_TOKEN está configurado.
func (s *AdminService) GetConfig() AdminConfig {
	return AdminConfig{
		BackendURL: s.baseURL,
		HasToken:   s.authToken != "",
	}
}

// SetAuthToken permite sobrescrever o token em memória durante a sessão atual.
func (s *AdminService) SetAuthToken(token string) {
	s.authToken = strings.TrimSpace(token)
}

func (s *AdminService) getJSON(path string, target any) error {
	if s.authToken == "" {
		return fmt.Errorf("BIP_AUTH_TOKEN não configurado")
	}

	req, err := http.NewRequest(http.MethodGet, s.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("falha ao criar requisição %s: %w", path, err)
	}
	req.Header.Set("Authorization", "Bearer "+s.authToken)

	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("falha de rede ao consultar %s: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("backend retornou HTTP %d em %s", resp.StatusCode, path)
	}

	if err := json.NewDecoder(resp.Body).Decode(target); err != nil {
		return fmt.Errorf("falha ao decodificar JSON de %s: %w", path, err)
	}
	return nil
}

// ListHosts consulta o inventário em tempo real de lojas online em /hosts.
func (s *AdminService) ListHosts() ([]HostInfo, error) {
	var payload struct {
		Hosts []HostInfo `json:"hosts"`
	}
	if err := s.getJSON("/hosts", &payload); err != nil {
		return nil, err
	}
	if payload.Hosts == nil {
		return []HostInfo{}, nil
	}
	return payload.Hosts, nil
}

// ListAuditLogs consulta o histórico persistente de sessões em /audit.
func (s *AdminService) ListAuditLogs() ([]AuditLog, error) {
	var payload struct {
		Logs []AuditLog `json:"logs"`
	}
	if err := s.getJSON("/audit", &payload); err != nil {
		return nil, err
	}
	if payload.Logs == nil {
		return []AuditLog{}, nil
	}
	return payload.Logs, nil
}

// GetICEServers obtém credenciais TURN efêmeras e servidores STUN em /ice-servers.
func (s *AdminService) GetICEServers() ([]ICEServerDTO, error) {
	var payload struct {
		ICEServers []ICEServerDTO `json:"iceServers"`
	}
	if err := s.getJSON("/ice-servers", &payload); err != nil {
		return nil, err
	}
	return payload.ICEServers, nil
}