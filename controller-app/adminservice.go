package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/update"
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

type HostEnrollment struct {
	Code      string `json:"code"`
	HostID    string `json:"hostId"`
	Hostname  string `json:"hostname"`
	ExpiresAt int64  `json:"expiresAt"`
}

type ManagedHost struct {
	ID        string `json:"id"`
	Hostname  string `json:"hostname"`
	CreatedAt string `json:"createdAt"`
	RevokedAt string `json:"revokedAt"`
	Status    string `json:"status"`
}

// AdminConfig expõe configurações não sensíveis necessárias ao frontend.
type AdminConfig struct {
	BackendURL string `json:"backendUrl"`
	HasToken   bool   `json:"hasToken"`
}

// AdminService centraliza chamadas autenticadas ao backend de sinalização e auditoria.
type AdminService struct {
	baseURL     string
	authToken   string
	client      *http.Client
	updateClient *update.Client
}

// NewAdminService inicializa o serviço lendo variáveis de ambiente do sistema operacional.
func NewAdminService() *AdminService {
	baseURL := strings.TrimRight(os.Getenv("BIP_SIGNAL_HTTP_URL"), "/")
	if baseURL == "" {
		baseURL = defaultBackendURL
	}
	manifestURL := os.Getenv("BIP_ADMIN_MANIFEST_URL")
	if manifestURL == "" {
		manifestURL = "https://bip-connect.onrender.com/manifest/admin.json"
	}
	adminUpdateClient := update.NovoClient("bip-admin", "1.0.0", "stable", manifestURL)
	return &AdminService{
		baseURL:       baseURL,
		authToken:     os.Getenv("BIP_AUTH_TOKEN"),
		client:        &http.Client{Timeout: 8 * time.Second},
		updateClient:  adminUpdateClient,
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

func (s *AdminService) CreateHostEnrollment(hostID, hostname string) (HostEnrollment, error) {
	var result HostEnrollment
	if s.authToken == "" {
		return result, fmt.Errorf("BIP_AUTH_TOKEN não configurado")
	}

	body, err := json.Marshal(map[string]string{
		"hostId":   hostID,
		"hostname": hostname,
	})
	if err != nil {
		return result, fmt.Errorf("falha ao serializar inscrição do host: %w", err)
	}

	req, err := http.NewRequest(http.MethodPost, s.baseURL+"/enrollments", strings.NewReader(string(body)))
	if err != nil {
		return result, fmt.Errorf("falha ao criar requisição de inscrição: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.authToken)
	req.Header.Set("Content-Type", "application/json")

	resp, err := s.client.Do(req)
	if err != nil {
		return result, fmt.Errorf("falha de rede ao criar inscrição: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusCreated {
		return result, fmt.Errorf("backend retornou HTTP %d ao criar inscrição", resp.StatusCode)
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return result, fmt.Errorf("falha ao decodificar código de inscrição: %w", err)
	}
	return result, nil
}

func (s *AdminService) ListManagedHosts() ([]ManagedHost, error) {
	var payload struct {
		Hosts []ManagedHost `json:"hosts"`
	}
	if err := s.getJSON("/managed-hosts", &payload); err != nil {
		return nil, err
	}
	if payload.Hosts == nil {
		return []ManagedHost{}, nil
	}
	return payload.Hosts, nil
}

func (s *AdminService) RevokeHost(hostID string) error {
	if s.authToken == "" {
		return fmt.Errorf("BIP_AUTH_TOKEN não configurado")
	}
	req, err := http.NewRequest(http.MethodDelete, s.baseURL+"/managed-hosts/"+url.PathEscape(hostID), nil)
	if err != nil {
		return fmt.Errorf("falha ao criar requisição de revogação: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.authToken)
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("falha de rede ao revogar host: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("backend retornou HTTP %d ao revogar host", resp.StatusCode)
	}
	return nil
}

// ReactivateHost reativa um host que havia sido revogado, tornando-o disponível novamente.
func (s *AdminService) ReactivateHost(hostID string) error {
	if s.authToken == "" {
		return fmt.Errorf("BIP_AUTH_TOKEN não configurado")
	}
	req, err := http.NewRequest(http.MethodPost, s.baseURL+"/managed-hosts/"+url.PathEscape(hostID)+"/reactivate", nil)
	if err != nil {
		return fmt.Errorf("falha ao criar requisição de reativação: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.authToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("falha de rede ao reativar host: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("backend retornou HTTP %d ao reativar host", resp.StatusCode)
	}
	return nil
}

// DisconnectHost encerra a conexão ativa de um host online.
func (s *AdminService) DisconnectHost(hostID string) error {
	if s.authToken == "" {
		return fmt.Errorf("BIP_AUTH_TOKEN não configurado")
	}
	req, err := http.NewRequest(http.MethodPost, s.baseURL+"/hosts/"+url.PathEscape(hostID)+"/disconnect", nil)
	if err != nil {
		return fmt.Errorf("falha ao criar requisição de desconexão: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.authToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return fmt.Errorf("falha de rede ao desconectar host: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK && resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("backend retornou HTTP %d ao desconectar host", resp.StatusCode)
	}
	return nil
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

// UpdateInfo representa o resultado de verificação de atualização.
type UpdateInfo struct {
	Versao  string `json:"versao"`
	Tamanho int64  `json:"tamanho"`
}

// VerificarUpdateAdmin verifica se há atualização disponível para o painel administrativo,
// consultando o manifesto exposto por BIP_ADMIN_MANIFEST_URL (padrão:
// https://bip-connect.onrender.com/manifest/admin.json).
func (s *AdminService) VerificarUpdateAdmin() (*UpdateInfo, error) {
	info, err := s.updateClient.VerificarAtualizacao()
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, nil
	}
	return &UpdateInfo{
		Versao:  info.Version,
		Tamanho: info.Size,
	}, nil
}

// GetSignalingURL solicita um ticket temporário e monta a URL WebSocket do controller para um host.
func (s *AdminService) GetSignalingURL(controllerID, hostID string) (string, error) {
	if s.authToken == "" {
		return "", fmt.Errorf("BIP_AUTH_TOKEN não configurado")
	}
	body, err := json.Marshal(map[string]string{
		"controllerId": controllerID,
		"hostId":       hostID,
	})
	if err != nil {
		return "", fmt.Errorf("falha ao serializar pedido de ticket WebSocket: %w", err)
	}
	req, err := http.NewRequest(http.MethodPost, s.baseURL+"/ws-tickets", strings.NewReader(string(body)))
	if err != nil {
		return "", fmt.Errorf("falha ao criar pedido de ticket WebSocket: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+s.authToken)
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.client.Do(req)
	if err != nil {
		return "", fmt.Errorf("falha de rede ao solicitar ticket WebSocket: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		return "", fmt.Errorf("backend retornou HTTP %d ao solicitar ticket WebSocket", resp.StatusCode)
	}
	var ticketResponse struct {
		Ticket string `json:"ticket"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&ticketResponse); err != nil {
		return "", fmt.Errorf("falha ao decodificar ticket WebSocket: %w", err)
	}
	if ticketResponse.Ticket == "" {
		return "", fmt.Errorf("backend retornou ticket WebSocket vazio")
	}

	wsBase := strings.Replace(s.baseURL, "https://", "wss://", 1)
	wsBase = strings.Replace(wsBase, "http://", "ws://", 1)
	q := url.Values{}
	q.Set("id", controllerID)
	q.Set("role", "controller")
	q.Set("host_id", hostID)
	q.Set("ticket", ticketResponse.Ticket)
	return wsBase + "/ws?" + q.Encode(), nil
}