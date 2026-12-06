// Package update implementa verificação e instalação de atualizações automáticas
// para o Bip Connect Host e o painel administrativo.
package update

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// VersionInfo contém metadados de uma nova versão disponível.
type VersionInfo struct {
	Version     string `json:"version"`
	URL         string `json:"url"`
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	PublishedAt string `json:"published_at"`
	Mandatory   bool   `json:"mandatory"`
	Changelog   string `json:"changelog"`
}

// Manifest representa o arquivo de manifesto de atualizações hospedado no servidor.
type Manifest struct {
	AppName   string       `json:"app_name"`
	Version   string       `json:"version"`
	Channel   string       `json:"channel"`
	Platform  string       `json:"platform"`
	Arch      string       `json:"arch"`
	Latest    VersionInfo  `json:"latest"`
	UpdatedAt string       `json:"updated_at"`
}

// Client gerencia consultas de atualização e instalação.
type Client struct {
	appName     string
	currentVer  string
	channel     string
	manifestURL string
	authToken   string
	httpClient  *http.Client
	onProgress  func(downloaded, total int64)
}

// NovoClient cria um cliente de atualização.
func NovoClient(appName, currentVersion, channel, manifestURL string) *Client {
	return &Client{
		appName:     appName,
		currentVer:  currentVersion,
		channel:     channel,
		manifestURL: manifestURL,
		httpClient:  &http.Client{Timeout: 30 * time.Second},
	}
}

// ComProgress define um callback para acompanhar o progresso do download.
func (c *Client) ComProgress(fn func(downloaded, total int64)) *Client {
	c.onProgress = fn
	return c
}

// ComAuthToken define um token de autenticação (Bearer) enviado nos requests ao servidor de update.
// Usado quando o servidor exige UPDATE_AUTH_TOKEN para proteger downloads de binários.
func (c *Client) ComAuthToken(token string) *Client {
	c.authToken = token
	return c
}

// aplicarAutorizacao adiciona o cabeçalho Authorization Bearer quando um token está configurado.
func (c *Client) aplicarAutorizacao(req *http.Request) {
	if c.authToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.authToken)
	}
}

// VerificarAtualizacao consulta o manifesto e retorna se há uma versão mais nova.
func (c *Client) VerificarAtualizacao() (*VersionInfo, error) {
	req, err := http.NewRequest(http.MethodGet, c.manifestURL, nil)
	if err != nil {
		return nil, fmt.Errorf("montar requisição de manifesto: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "BipConnect-Update/"+c.currentVer)
	c.aplicarAutorizacao(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("consultar manifesto de atualização: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("manifesto retornou HTTP %d", resp.StatusCode)
	}

	var manifest Manifest
	if err := json.NewDecoder(resp.Body).Decode(&manifest); err != nil {
		return nil, fmt.Errorf("decodificar manifesto: %w", err)
	}

	if manifest.Platform != runtime.GOOS || manifest.Arch != runtime.GOARCH {
		return nil, nil // plataforma diferente, não há atualização para este SO
	}

	if manifest.Latest.Version == "" {
		return nil, nil
	}

	if !versaoMaior(manifest.Latest.Version, c.currentVer) {
		return nil, nil // já está na versão mais recente
	}

	return &manifest.Latest, nil
}

// BaixarAtualizacao baixa o novo binário e grava em um arquivo temporário.
func (c *Client) BaixarAtualizacao(info *VersionInfo) (string, error) {
	req, err := http.NewRequest(http.MethodGet, info.URL, nil)
	if err != nil {
		return "", fmt.Errorf("montar requisição de download: %w", err)
	}
	c.aplicarAutorizacao(req)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("baixar atualização: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download retornou HTTP %d", resp.StatusCode)
	}

	total := resp.ContentLength
	if total <= 0 && info.Size > 0 {
		total = info.Size
	}

	tmpFile, err := os.CreateTemp("", "bip-connect-update-*.exe")
	if err != nil {
		return "", fmt.Errorf("criar arquivo temporário: %w", err)
	}
	defer tmpFile.Close()

	hash := sha256.New()
	w := io.MultiWriter(tmpFile, hash)

	var downloaded int64
	buf := make([]byte, 32*1024)
	for {
		n, err := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := w.Write(buf[:n]); werr != nil {
				tmpFile.Close()
				os.Remove(tmpFile.Name())
				return "", fmt.Errorf("gravar atualização: %w", werr)
			}
			downloaded += int64(n)
			if c.onProgress != nil && total > 0 {
				c.onProgress(downloaded, total)
			}
		}
		if err == io.EOF {
			break
		}
		if err != nil {
			tmpFile.Close()
			os.Remove(tmpFile.Name())
			return "", fmt.Errorf("ler resposta de download: %w", err)
		}
	}

	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
		return "", fmt.Errorf("sincronizar arquivo temporário: %w", err)
	}

	// Verifica integridade pelo SHA-256
	expectedHash, err := hex.DecodeString(info.SHA256)
	if err != nil {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
		return "", fmt.Errorf("hash SHA-256 inválido no manifesto: %w", err)
	}
	actualHash := hash.Sum(nil)
	if !bytesIguais(expectedHash, actualHash) {
		tmpFile.Close()
		os.Remove(tmpFile.Name())
		return "", errors.New("falha na verificação de integridade: hash SHA-256 não confere")
	}

	return tmpFile.Name(), nil
}

// AplicarAtualizacao substitui o binário em execução pelo novo baixado.
// No Windows, renomeia o binário atual para .old e move o novo para o lugar.
func (c *Client) AplicarAtualizacao(novoBinario string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("obter caminho do executável atual: %w", err)
	}

	backup := exe + ".old"

	// Remove backup anterior se existir
	_ = os.Remove(backup)

	// No Windows, não é possível sobrescrever um executável em execução,
	// então renomeamos o atual e movemos o novo.
	if err := os.Rename(exe, backup); err != nil {
		return fmt.Errorf("renomear executável atual: %w", err)
	}

	if err := os.Rename(novoBinario, exe); err != nil {
		// Tenta restaurar o original em caso de falha
		_ = os.Rename(backup, exe)
		return fmt.Errorf("mover novo binário para o lugar: %w", err)
	}

	// Remove o backup após sucesso
	_ = os.Remove(backup)

	return nil
}

// IniciarReiniciado reinicia o aplicativo após a atualização.
// No Windows, usa o shell para iniciar o novo executável e fecha o atual.
func (c *Client) IniciarReiniciado() error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("obter caminho do executável: %w", err)
	}

	cmd := exec.Command(exe)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin

	if err := cmd.Start(); err != nil {
		return fmt.Errorf("iniciar nova instância: %w", err)
	}

	return nil
}

// bytesIguais compara dois slices de byte de forma constante.
func bytesIguais(a, b []byte) bool {
	if len(a) != len(b) {
		return false
	}
	var diff byte
	for i := range a {
		diff |= a[i] ^ b[i]
	}
	return diff == 0
}

// versaoMaior compara duas versões semânticas (major.minor.patch).
func versaoMaior(nova, atual string) bool {
	return compararVersao(nova, atual) > 0
}

// compararVersao retorna 1 se a > b, -1 se a < b, 0 se iguais.
func compararVersao(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	maxLen := len(pa)
	if len(pb) > maxLen {
		maxLen = len(pb)
	}
	for i := 0; i < maxLen; i++ {
		var va, vb int
		if i < len(pa) {
			fmt.Sscanf(pa[i], "%d", &va)
		}
		if i < len(pb) {
			fmt.Sscanf(pb[i], "%d", &vb)
		}
		if va > vb {
			return 1
		}
		if va < vb {
			return -1
		}
	}
	return 0
}

// VerificarEAplicar executa o fluxo completo: verificar, baixar, aplicar e reiniciar.
func (c *Client) VerificarEAplicar() (*VersionInfo, error) {
	info, err := c.VerificarAtualizacao()
	if err != nil {
		return nil, err
	}
	if info == nil {
		return nil, nil // sem atualização
	}

	novoBinario, err := c.BaixarAtualizacao(info)
	if err != nil {
		return info, err
	}
	defer os.Remove(novoBinario)

	if err := c.AplicarAtualizacao(novoBinario); err != nil {
		return info, err
	}

	return info, nil
}
