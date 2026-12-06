// Package filetransfer gerencia transferências de arquivos entre host e controller
// via DataChannel WebRTC, inspirado no protocolo cliprdr do RustDesk.
//
// Fluxo de download (host -> controller):
//   1. Controller solicita lista de arquivos (ArquivoListaRequest)
//   2. Host responde com lista disponível (ArquivoListaResponse)
//   3. Controller solicita chunks (ArquivoDownloadRequest)
//   4. Host envia chunks (ArquivoDownloadResponse)
//   5. Controller grava chunks no disco local
//
// Fluxo de upload (controller -> host):
//   1. Controller oferece arquivo (ArquivoUploadOffer)
//   2. Host aceita ou recusa (ArquivoUploadAceite)
//   3. Controller envia chunks (ArquivoUploadChunk)
//   4. Host grava no disco e confirma (ArquivoUploadConcluido)
//
// Todas as mensagens trafegam pelo DataChannel "arquivos" separado dos canais
// "tela" e "input".
package filetransfer

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/capture"
	"github.com/DevMiguelOliveira/bip-connect/pkg/protocol"
)

// GerenteTransferencia coordena todas as transferências de arquivo ativas.
type GerenteTransferencia struct {
	mu        sync.RWMutex
	downloads map[string]*TransferenciaDownload // key = arquivoID
	uploads   map[string]*TransferenciaUpload   // key = arquivoID
	downloadDir string                         // diretório local para downloads do controller
	uploadDir   string                         // diretório local para uploads do host
	capturer    *capture.ScreenCapturer        // captador de tela para troca de monitor
	log         *slog.Logger
}

// TransferenciaDownload representa um download em andamento (arquivo do host para o controller).
type TransferenciaDownload struct {
	ArquivoID       string    `json:"arquivo_id"`
	Nome            string    `json:"nome"`
	Tamanho         int64     `json:"tamanho"`
	BytesRecebidos  int64     `json:"bytes_recebidos"`
	Percentual      float64   `json:"percentual"`
	Status          string    `json:"status"` // "transferindo", "concluido", "cancelado", "erro"
	CaminhoLocal    string    `json:"caminho_local,omitempty"`
	IniciadoEm      time.Time `json:"iniciado_em"`
	ConcluidoEm     *time.Time `json:"concluido_em,omitempty"`
	Erro            string    `json:"erro,omitempty"`
	arquivo         *os.File
	mu              sync.Mutex
	cancel          chan struct{}
	concluido       chan struct{}
}

// TransferenciaUpload representa um upload em andamento (arquivo do controller para o host).
type TransferenciaUpload struct {
	ArquivoID      string    `json:"arquivo_id"`
	Nome           string    `json:"nome"`
	Tamanho        int64     `json:"tamanho"`
	BytesEnviados  int64     `json:"bytes_enviados"`
	Percentual     float64   `json:"percentual"`
	Status         string    `json:"status"` // "transferindo", "concluido", "cancelado", "erro"
	CaminhoLocal   string    `json:"caminho_local,omitempty"`
	IniciadoEm     time.Time `json:"iniciado_em"`
	ConcluidoEm    *time.Time `json:"concluido_em,omitempty"`
	Erro           string    `json:"erro,omitempty"`
	arquivo        *os.File
	mu             sync.Mutex
	cancel         chan struct{}
	concluido      chan struct{}
}

// NovoGerente cria um gerente de transferências de arquivos.
// downloadDir é onde arquivos baixados do host serão gravados (controller).
// uploadDir é onde arquivos enviados pelo controller serão gravados (host).
func NovoGerente(downloadDir, uploadDir string, log *slog.Logger) *GerenteTransferencia {
	if log == nil {
		log = slog.New(slog.NewTextHandler(os.Stdout, nil))
	}
	return &GerenteTransferencia{
		downloads:   make(map[string]*TransferenciaDownload),
		uploads:     make(map[string]*TransferenciaUpload),
		downloadDir: downloadDir,
		uploadDir:   uploadDir,
		log:         log,
	}
}

// SetCapturer injeta o captador de tela usado para trocar o monitor capturado.
func (g *GerenteTransferencia) SetCapturer(capturer *capture.ScreenCapturer) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.capturer = capturer
}

// novoID gera um identificador único para uma transferência.
func novoID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b)
}

// ListarArquivosHost escaneia o diretório de uploads do host e retorna a lista de arquivos disponíveis.
func (g *GerenteTransferencia) ListarArquivosHost() []protocol.ArquivoInfo {
	g.mu.RLock()
	defer g.mu.RUnlock()

	if g.uploadDir == "" {
		return nil
	}

	infos, err := os.ReadDir(g.uploadDir)
	if err != nil {
		g.log.Warn("falha ao listar arquivos do host", "diretorio", g.uploadDir, "erro", err)
		return nil
	}

	var resultado []protocol.ArquivoInfo
	for _, info := range infos {
		if info.IsDir() {
			continue
		}
		tamanho := int64(0)
		if infoFile, err := info.Info(); err == nil {
			tamanho = infoFile.Size()
		}
		resultado = append(resultado, protocol.ArquivoInfo{
			ID:      info.Name(), // usa o nome do arquivo como ID
			Nome:    info.Name(),
			Tamanho: tamanho,
			Origem:  "host",
			Status:  "disponivel",
		})
	}
	return resultado
}

// caminhoArquivoHost retorna o caminho completo de um arquivo no diretório de uploads do host.
func (g *GerenteTransferencia) caminhoArquivoHost(nomeArquivo string) string {
	if g.uploadDir == "" {
		return ""
	}
	return filepath.Join(g.uploadDir, nomeArquivo)
}

// ProcessarMensagemHost processa uma mensagem recebida do controller no DataChannel "arquivos".
// Retorna a resposta a ser enviada de volta (ou nil se não houver resposta direta).
func (g *GerenteTransferencia) ProcessarMensagemHost(msg []byte) ([]byte, error) {
	var tipoEstrutura struct {
		Tipo string `json:"tipo"`
	}
	if err := json.Unmarshal(msg, &tipoEstrutura); err != nil {
		return nil, fmt.Errorf("mensagem de arquivo malformada: %w", err)
	}

	switch tipoEstrutura.Tipo {
	case "arquivo_lista_request":
		return g.handleListaRequestHost()
	case "arquivo_download_request":
		var req protocol.ArquivoDownloadRequest
		if err := json.Unmarshal(msg, &req); err != nil {
			return nil, fmt.Errorf("falha ao decodificar download request: %w", err)
		}
		return g.handleDownloadRequestHost(req)
	case "arquivo_upload_offer":
		var req protocol.ArquivoUploadOffer
		if err := json.Unmarshal(msg, &req); err != nil {
			return nil, fmt.Errorf("falha ao decodificar upload offer: %w", err)
		}
		return g.handleUploadOfferHost(req)
	case "arquivo_upload_chunk":
		var chunk protocol.ArquivoUploadChunk
		if err := json.Unmarshal(msg, &chunk); err != nil {
			return nil, fmt.Errorf("falha ao decodificar upload chunk: %w", err)
		}
		if err := g.handleUploadChunkHost(chunk); err != nil {
			return nil, err
		}
		return nil, nil // sem resposta imediata; confirmação vem no final
	case "arquivo_upload_concluido":
		var concl protocol.ArquivoUploadConcluido
		if err := json.Unmarshal(msg, &concl); err != nil {
			return nil, fmt.Errorf("falha ao decodificar upload concluido: %w", err)
		}
		return g.handleUploadConcluidoHost(concl)
	case "arquivo_cancel_request":
		var req protocol.ArquivoCancelRequest
		if err := json.Unmarshal(msg, &req); err != nil {
			return nil, fmt.Errorf("falha ao decodificar cancel request: %w", err)
		}
		g.CancelarDownload(req.ArquivoID)
		return nil, nil
	case "monitor_lista_request":
		return g.handleMonitorListaRequest()
	case "monitor_trocar_request":
		var req protocol.MonitorTrocarRequest
		if err := json.Unmarshal(msg, &req); err != nil {
			return nil, fmt.Errorf("falha ao decodificar monitor trocar request: %w", err)
		}
		return g.handleMonitorTrocarRequest(req)
	default:
		return nil, fmt.Errorf("tipo de mensagem de arquivo desconhecido: %s", tipoEstrutura.Tipo)
	}
}

// handleMonitorListaRequest retorna a lista de displays disponíveis no host.
func (g *GerenteTransferencia) handleMonitorListaRequest() ([]byte, error) {
	monitores := capture.ListarDisplays()
	displayInfos := make([]protocol.DisplayInfo, 0, len(monitores))
	for _, m := range monitores {
		displayInfos = append(displayInfos, protocol.DisplayInfo{
			ID:      m.ID,
			Name:    m.Name,
			Ativo:   m.Ativo,
			Largura: m.Largura,
			Altura:  m.Altura,
		})
	}
	resp := protocol.MonitorListaResponse{Monitores: displayInfos}
	return json.Marshal(resp)
}

// handleMonitorTrocarRequest solicita ao captador de tela para trocar o monitor ativo.
func (g *GerenteTransferencia) handleMonitorTrocarRequest(req protocol.MonitorTrocarRequest) ([]byte, error) {
	g.mu.RLock()
	capturer := g.capturer
	g.mu.RUnlock()

	if capturer == nil {
		return json.Marshal(protocol.MonitorTrocarResponse{
			MonitorID: req.MonitorID,
			Sucesso:   false,
			Mensagem:  "captador de tela não disponível",
		})
	}

	monitores := capture.ListarDisplays()
	valido := false
	for _, m := range monitores {
		if m.ID == req.MonitorID {
			valido = true
			break
		}
	}

	if !valido {
		return json.Marshal(protocol.MonitorTrocarResponse{
			MonitorID: req.MonitorID,
			Sucesso:   false,
			Mensagem:  "monitor não encontrado",
		})
	}

	if err := capturer.TrocarMonitor(uint32(req.MonitorID)); err != nil {
		slog.Warn("falha ao trocar monitor via DXGI; fallback GDI será usado", "monitor", req.MonitorID, "erro", err)
	}

	return json.Marshal(protocol.MonitorTrocarResponse{
		MonitorID: req.MonitorID,
		Sucesso:   true,
	})
}

// handleListaRequestHost monta a resposta com a lista de arquivos disponíveis no host.
func (g *GerenteTransferencia) handleListaRequestHost() ([]byte, error) {
	arquivos := g.ListarArquivosHost()
	resp := protocol.ArquivoListaResponse{Arquivos: arquivos}
	return json.Marshal(resp)
}

// handleDownloadRequestHost inicia um download solicitado pelo controller.
// O controller receberá chunks via mensagens separadas enviadas pelo host.
func (g *GerenteTransferencia) handleDownloadRequestHost(req protocol.ArquivoDownloadRequest) ([]byte, error) {
	caminho := g.caminhoArquivoHost(req.ArquivoID)
	if caminho == "" {
		return nil, errors.New("diretório de uploads não configurado")
	}

	info, err := os.Stat(caminho)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, fmt.Errorf("arquivo não encontrado no host: %s", req.ArquivoID)
		}
		return nil, fmt.Errorf("falha ao verificar arquivo: %w", err)
	}

	if req.Offset < 0 || req.Offset >= info.Size() {
		return nil, fmt.Errorf("offset inválido: %d (arquivo tem %d bytes)", req.Offset, info.Size())
	}

	tamanhoChunk := req.Tamanho
	if tamanhoChunk <= 0 {
		tamanhoChunk = 64 * 1024 // 64 KiB padrão
	}
	if tamanhoChunk > 256*1024 {
		tamanhoChunk = 256 * 1024 // teto de segurança para SCTP
	}

	restante := info.Size() - req.Offset
	if tamanhoChunk > restante {
		tamanhoChunk = restante
	}

	arquivo, err := os.Open(caminho)
	if err != nil {
		return nil, fmt.Errorf("falha ao abrir arquivo: %w", err)
	}
	defer arquivo.Close()

	if _, err := arquivo.Seek(req.Offset, io.SeekStart); err != nil {
		return nil, fmt.Errorf("falha ao posicionar leitura: %w", err)
	}

	dados := make([]byte, tamanhoChunk)
	lidos, err := io.ReadFull(arquivo, dados)
	if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
		return nil, fmt.Errorf("falha ao ler chunk: %w", err)
	}
	dados = dados[:lidos]

	resp := protocol.ArquivoDownloadResponse{
		ArquivoID: req.ArquivoID,
		Offset:    req.Offset,
		Tamanho:   int64(lidos),
		Dados:     dados,
		Concluido: req.Offset+int64(lidos) >= info.Size(),
	}
	return json.Marshal(resp)
}

// handleUploadOfferHost registra uma oferta de upload do controller.
func (g *GerenteTransferencia) handleUploadOfferHost(offer protocol.ArquivoUploadOffer) ([]byte, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.uploadDir == "" {
		return json.Marshal(protocol.ArquivoUploadAceite{
			ArquivoID: offer.ArquivoID,
			Aceito:    false,
		})
	}

	if _, exists := g.uploads[offer.ArquivoID]; exists {
		return json.Marshal(protocol.ArquivoUploadAceite{
			ArquivoID: offer.ArquivoID,
			Aceito:    false,
		})
	}

	caminho := filepath.Join(g.uploadDir, SanitizarNomeArquivo(offer.Nome))
	arquivo, err := os.OpenFile(caminho, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		g.log.Warn("falha ao criar arquivo para upload", "arquivo", offer.Nome, "erro", err)
		return json.Marshal(protocol.ArquivoUploadAceite{
			ArquivoID: offer.ArquivoID,
			Aceito:    false,
		})
	}

	t := &TransferenciaUpload{
		ArquivoID:   offer.ArquivoID,
		Nome:        offer.Nome,
		Tamanho:     offer.Tamanho,
		Status:      "transferindo",
		CaminhoLocal: caminho,
		IniciadoEm:  time.Now(),
		arquivo:     arquivo,
		cancel:      make(chan struct{}),
		concluido:   make(chan struct{}),
	}
	g.uploads[offer.ArquivoID] = t

	go func() {
		<-t.concluido
		arquivo.Close()
	}()

	return json.Marshal(protocol.ArquivoUploadAceite{
		ArquivoID: offer.ArquivoID,
		Aceito:    true,
		Caminho:   caminho,
	})
}

// handleUploadChunkHost grava um chunk recebido do controller.
func (g *GerenteTransferencia) handleUploadChunkHost(chunk protocol.ArquivoUploadChunk) error {
	g.mu.RLock()
	t, exists := g.uploads[chunk.ArquivoID]
	g.mu.RUnlock()

	if !exists {
		return fmt.Errorf("upload não encontrado: %s", chunk.ArquivoID)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	select {
	case <-t.cancel:
		return errors.New("upload cancelado")
	default:
	}

	if _, err := t.arquivo.WriteAt(chunk.Dados, chunk.Offset); err != nil {
		return fmt.Errorf("falha ao gravar chunk: %w", err)
	}

	t.BytesEnviados += int64(len(chunk.Dados))
	if t.Tamanho > 0 {
		t.Percentual = float64(t.BytesEnviados) / float64(t.Tamanho) * 100
	}

	g.log.Info("chunk de upload gravado",
		"arquivo_id", chunk.ArquivoID,
		"offset", chunk.Offset,
		"tamanho", len(chunk.Dados),
		"percentual", fmt.Sprintf("%.1f%%", t.Percentual),
	)

	return nil
}

// handleUploadConcluidoHost finaliza um upload no host.
func (g *GerenteTransferencia) handleUploadConcluidoHost(concl protocol.ArquivoUploadConcluido) ([]byte, error) {
	g.mu.Lock()
	t, exists := g.uploads[concl.ArquivoID]
	if exists {
		delete(g.uploads, concl.ArquivoID)
	}
	g.mu.Unlock()

	if !exists {
		return json.Marshal(protocol.ArquivoUploadConcluido{
			ArquivoID: concl.ArquivoID,
			Sucesso:   false,
			Mensagem:  "transferência não encontrada",
		})
	}

	close(t.cancel)
	close(t.concluido)

	t.mu.Lock()
	if concl.Sucesso {
		t.Status = "concluido"
	} else {
		t.Status = "erro"
		t.Erro = concl.Mensagem
	}
	agora := time.Now()
	t.ConcluidoEm = &agora
	t.mu.Unlock()

	if t.arquivo != nil {
		t.arquivo.Close()
	}

	return json.Marshal(protocol.ArquivoUploadConcluido{
		ArquivoID: concl.ArquivoID,
		Sucesso:   concl.Sucesso,
		Mensagem:  concl.Mensagem,
	})
}

// IniciarDownload inicia um download de um arquivo do host.
// O callback onChunk é invocado para cada chunk recebido; onProgress para atualizações de progresso.
func (g *GerenteTransferencia) IniciarDownload(arquivoID, nomeArquivo string, tamanho int64) (*TransferenciaDownload, error) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if _, exists := g.downloads[arquivoID]; exists {
		return nil, fmt.Errorf("download já em andamento: %s", arquivoID)
	}

	if g.downloadDir == "" {
		return nil, errors.New("diretório de downloads não configurado")
	}

	nomeSeguro := SanitizarNomeArquivo(nomeArquivo)
	caminho := filepath.Join(g.downloadDir, nomeSeguro)
	arquivo, err := os.OpenFile(caminho, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, fmt.Errorf("falha ao criar arquivo local: %w", err)
	}

	t := &TransferenciaDownload{
		ArquivoID:     arquivoID,
		Nome:          nomeArquivo,
		Tamanho:       tamanho,
		Status:        "transferindo",
		CaminhoLocal:  caminho,
		IniciadoEm:    time.Now(),
		arquivo:       arquivo,
		cancel:        make(chan struct{}),
		concluido:     make(chan struct{}),
	}
	g.downloads[arquivoID] = t

	go func() {
		defer func() {
			arquivo.Close()
			close(t.concluido)
		}()
	}()

	return t, nil
}

// GravarChunkDownload grava um chunk recebido do host no arquivo local.
func (g *GerenteTransferencia) GravarChunkDownload(arquivoID string, offset int64, dados []byte, concluido bool) error {
	g.mu.RLock()
	t, exists := g.downloads[arquivoID]
	g.mu.RUnlock()

	if !exists {
		return fmt.Errorf("download não encontrado: %s", arquivoID)
	}

	t.mu.Lock()
	defer t.mu.Unlock()

	select {
	case <-t.cancel:
		return errors.New("download cancelado")
	default:
	}

	if _, err := t.arquivo.WriteAt(dados, offset); err != nil {
		t.Status = "erro"
		t.Erro = err.Error()
		return fmt.Errorf("falha ao gravar chunk: %w", err)
	}

	t.BytesRecebidos += int64(len(dados))
	if t.Tamanho > 0 {
		t.Percentual = float64(t.BytesRecebidos) / float64(t.Tamanho) * 100
	}

	if concluido {
		t.Status = "concluido"
		agora := time.Now()
		t.ConcluidoEm = &agora
		close(t.cancel)
	}

	return nil
}

// CancelarDownload cancela um download em andamento.
func (g *GerenteTransferencia) CancelarDownload(arquivoID string) {
	g.mu.Lock()
	t, exists := g.downloads[arquivoID]
	if exists {
		delete(g.downloads, arquivoID)
	}
	g.mu.Unlock()

	if !exists {
		return
	}

	close(t.cancel)
	t.mu.Lock()
	t.Status = "cancelado"
	agora := time.Now()
	t.ConcluidoEm = &agora
	t.mu.Unlock()

	if t.arquivo != nil {
		t.arquivo.Close()
	}
	if t.CaminhoLocal != "" {
		_ = os.Remove(t.CaminhoLocal)
	}
}

// ListarDownloads retorna todos os downloads conhecidos (ativos e concluídos).
func (g *GerenteTransferencia) ListarDownloads() []*TransferenciaDownload {
	g.mu.RLock()
	defer g.mu.RUnlock()

	lista := make([]*TransferenciaDownload, 0, len(g.downloads))
	for _, t := range g.downloads {
		lista = append(lista, t)
	}
	return lista
}

// ListarUploads retorna todos os uploads conhecidos.
func (g *GerenteTransferencia) ListarUploads() []*TransferenciaUpload {
	g.mu.RLock()
	defer g.mu.RUnlock()

	lista := make([]*TransferenciaUpload, 0, len(g.uploads))
	for _, t := range g.uploads {
		lista = append(lista, t)
	}
	return lista
}

// ObterDownload retorna um download pelo ID.
func (g *GerenteTransferencia) ObterDownload(arquivoID string) (*TransferenciaDownload, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	t, ok := g.downloads[arquivoID]
	if !ok {
		return nil, false
	}
	return t, true
}

// ObterUpload retorna um upload pelo ID.
func (g *GerenteTransferencia) ObterUpload(arquivoID string) (*TransferenciaUpload, bool) {
	g.mu.RLock()
	defer g.mu.RUnlock()
	t, ok := g.uploads[arquivoID]
	if !ok {
		return nil, false
	}
	return t, true
}

// SanitizarNomeArquivo remove caracteres perigosos de um nome de arquivo para prevenir path traversal.
func SanitizarNomeArquivo(nome string) string {
	nome = filepath.Clean(nome)
	nome = strings.ReplaceAll(nome, "..", "_")
	nome = strings.ReplaceAll(nome, "/", "_")
	nome = strings.ReplaceAll(nome, "\\", "_")
	nome = strings.ReplaceAll(nome, ":", "_")
	nome = strings.ReplaceAll(nome, "*", "_")
	nome = strings.ReplaceAll(nome, "?", "_")
	nome = strings.ReplaceAll(nome, "\"", "_")
	nome = strings.ReplaceAll(nome, "<", "_")
	nome = strings.ReplaceAll(nome, ">", "_")
	nome = strings.ReplaceAll(nome, "|", "_")
	return nome
}

// ObterExtensao retorna a extensão de um arquivo (com ponto).
func ObterExtensao(nomeArquivo string) string {
	return filepath.Ext(nomeArquivo)
}

// MimeTypeFromExt infere o MIME type a partir da extensão.
func MimeTypeFromExt(ext string) string {
	return mime.TypeByExtension(ext)
}