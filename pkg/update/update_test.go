package update

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

// novoClientDeTeste cria um Client apontando para um servidor httptest.
func novoClientDeTeste(ts *httptest.Server, appName, currentVersion string) *Client {
	c := NovoClient(appName, currentVersion, "stable", ts.URL+"/manifest/host.json")
	c.httpClient = ts.Client()
	return c
}

func TestVersaoMaior(t *testing.T) {
	tests := []struct {
		nova, atual string
		esperado    bool
	}{
		{"1.0.1", "1.0.0", true},
		{"1.1.0", "1.0.9", true},
		{"2.0.0", "1.9.9", true},
		{"1.0.0", "1.0.0", false},
		{"0.9.9", "1.0.0", false},
		{"1.0.1", "1.0.2", false},
		{"1.10.0", "1.2.0", true},
	}
	for _, tc := range tests {
		if got := versaoMaior(tc.nova, tc.atual); got != tc.esperado {
			t.Errorf("versaoMaior(%q, %q) = %v, quer %v", tc.nova, tc.atual, got, tc.esperado)
		}
	}
}

func TestVerificarAtualizacaoQuandoHaVersaoNova(t *testing.T) {
	conteudo := []byte("conteudo-fake-do-binario")
	hash := sha256.Sum256(conteudo)
	sha256Hex := hex.EncodeToString(hash[:])

	var ts *httptest.Server
	ts = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/manifest/host.json") {
			manifesto := fmt.Sprintf(`{
  "app_name": "bip-host",
  "version": "1.0.0",
  "channel": "stable",
  "platform": "windows",
  "arch": "amd64",
  "latest": {
    "version": "1.0.1",
    "url": "%s/downloads/bip-host.exe",
    "sha256": "%s",
    "size": %d,
    "published_at": "2026-12-05T00:00:00Z",
    "mandatory": false,
    "changelog": "teste"
  },
  "updated_at": "2026-12-05T00:00:00Z"
}`, ts.URL, sha256Hex, len(conteudo))
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(manifesto))
			return
		}
		if strings.HasSuffix(r.URL.Path, "/downloads/bip-host.exe") {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(conteudo)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	c := novoClientDeTeste(ts, "bip-host", "1.0.0")
	info, err := c.VerificarAtualizacao()
	if err != nil {
		t.Fatalf("VerificarAtualizacao retornou erro: %v", err)
	}
	if info == nil {
		t.Fatal("esperava uma atualização disponível")
	}
	if info.Version != "1.0.1" {
		t.Errorf("versão esperada 1.0.1, obteve %s", info.Version)
	}
	if info.SHA256 != sha256Hex {
		t.Errorf("SHA-256 esperado %s, obteve %s", sha256Hex, info.SHA256)
	}
}

func TestVerificarAtualizacaoQuandoJaEstaNaUltimaVersao(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/manifest/host.json") {
			manifesto := `{
  "app_name": "bip-host",
  "version": "1.0.0",
  "channel": "stable",
  "platform": "windows",
  "arch": "amd64",
  "latest": {
    "version": "1.0.0",
    "url": "https://example.com/bip-host.exe",
    "sha256": "abc",
    "size": 100,
    "published_at": "2026-12-05T00:00:00Z",
    "mandatory": false,
    "changelog": "teste"
  },
  "updated_at": "2026-12-05T00:00:00Z"
}`
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(manifesto))
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	c := novoClientDeTeste(ts, "bip-host", "1.0.0")
	info, err := c.VerificarAtualizacao()
	if err != nil {
		t.Fatalf("VerificarAtualizacao retornou erro: %v", err)
	}
	if info != nil {
		t.Errorf("esperava nil (sem atualização), obteve %+v", info)
	}
}

func TestBaixarAtualizacaoComHashValido(t *testing.T) {
	conteudo := []byte("conteudo-do-binario-para-teste")
	hash := sha256.Sum256(conteudo)
	sha256Hex := hex.EncodeToString(hash[:])

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/downloads/bip-host.exe") {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(conteudo)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	info := &VersionInfo{
		Version: "1.0.1",
		URL:     ts.URL + "/downloads/bip-host.exe",
		SHA256:  sha256Hex,
		Size:    int64(len(conteudo)),
	}

	c := NovoClient("bip-host", "1.0.0", "stable", "")
	c.httpClient = ts.Client()

	arquivo, err := c.BaixarAtualizacao(info)
	if err != nil {
		t.Fatalf("BaixarAtualizacao retornou erro: %v", err)
	}
	defer os.Remove(arquivo)

	gravado, err := os.ReadFile(arquivo)
	if err != nil {
		t.Fatalf("ler arquivo gravado: %v", err)
	}
	if string(gravado) != string(conteudo) {
		t.Errorf("conteúdo baixado não confere: esperava %q, obteve %q", string(conteudo), string(gravado))
	}
}

func TestBaixarAtualizacaoRejeitaHashInvalido(t *testing.T) {
	conteudo := []byte("conteudo-do-binario")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/downloads/bip-host.exe") {
			w.Header().Set("Content-Type", "application/octet-stream")
			_, _ = w.Write(conteudo)
			return
		}
		w.WriteHeader(http.StatusNotFound)
	}))
	defer ts.Close()

	hashErrado := sha256.Sum256([]byte("conteudo-errado"))
	sha256Errado := hex.EncodeToString(hashErrado[:])

	info := &VersionInfo{
		Version: "1.0.1",
		URL:     ts.URL + "/downloads/bip-host.exe",
		SHA256:  sha256Errado,
		Size:    int64(len(conteudo)),
	}

	c := NovoClient("bip-host", "1.0.0", "stable", "")
	c.httpClient = ts.Client()

	_, err := c.BaixarAtualizacao(info)
	if err == nil {
		t.Fatal("esperava erro de integridade, mas BaixarAtualizacao não retornou erro")
	}
	if !strings.Contains(err.Error(), "hash SHA-256 não confere") {
		t.Errorf("erro esperado sobre SHA-256, obteve: %v", err)
	}
}
