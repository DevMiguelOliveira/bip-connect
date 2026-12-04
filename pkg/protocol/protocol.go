package protocol

import "encoding/json"

// EventoInput representa um comando de mouse ou teclado enviado pelo controller via DataChannel.
type EventoInput struct {
	Tipo  string  `json:"tipo"`            // "mover", "mouse_down", "mouse_up", "mouse_wheel", "key_down", "key_up" (+ legados)
	X     float64 `json:"x,omitempty"`     // Coordenada horizontal normalizada [0.0, 1.0]
	Y     float64 `json:"y,omitempty"`     // Coordenada vertical normalizada [0.0, 1.0]
	Botao string  `json:"botao,omitempty"` // "left", "right" ou "middle"
	Delta int     `json:"delta,omitempty"` // Deslocamento vertical do scroll (múltiplos de 120)
	Tecla string  `json:"tecla,omitempty"` // Valor de KeyboardEvent.key
	Ctrl  bool    `json:"ctrl,omitempty"`  // Indica modificador Ctrl ativo
	Alt   bool    `json:"alt,omitempty"`   // Indica modificador Alt ativo
	Meta  bool    `json:"meta,omitempty"`  // Indica modificador Win/Meta ativo
}

// MensagemSinal representa o envelope trocado via servidor de sinalização WebSocket.
type MensagemSinal struct {
	De    string          `json:"de"`
	Para  string          `json:"para"`
	Tipo  string          `json:"tipo"` // "offer", "answer", "ice", "error" ou "session_end"
	Dados json.RawMessage `json:"dados"`
}

// ---- Protocolo de Transferência de Arquivos (DataChannel "arquivos") ----

// ArquivoInfo descreve um arquivo disponível para transferência.
type ArquivoInfo struct {
	ID      string `json:"id"`      // identificador único da transferência
	Nome    string `json:"nome"`    // nome do arquivo
	Tamanho int64  `json:"tamanho"` // tamanho em bytes
	Origem  string `json:"origem"`  // "host" (envio do host) ou "controller" (envio do controller)
	Status  string `json:"status"`  // "disponivel", "transferindo", "concluido", "cancelado", "erro"
}

// ArquivoListaRequest é enviado pelo controller para solicitar lista de arquivos do host.
type ArquivoListaRequest struct {
	HostID string `json:"host_id"`
}

// ArquivoListaResponse é a resposta do host com a lista de arquivos disponíveis.
type ArquivoListaResponse struct {
	Arquivos []ArquivoInfo `json:"arquivos"`
}

// ArquivoDownloadRequest solicita o download de um arquivo pelo controller.
type ArquivoDownloadRequest struct {
	ArquivoID string `json:"arquivo_id"`
	Offset    int64  `json:"offset"`  // byte de início do chunk
	Tamanho   int64  `json:"tamanho"` // tamanho do chunk solicitado
}

// ArquivoDownloadResponse envia um chunk de dados do arquivo.
type ArquivoDownloadResponse struct {
	ArquivoID string `json:"arquivo_id"`
	Offset    int64  `json:"offset"`
	Tamanho   int64  `json:"tamanho"`
	Dados     []byte `json:"dados"`   // base64 do chunk
	Concluido bool   `json:"concluido"`
}

// ArquivoCancelRequest cancela uma transferência em andamento.
type ArquivoCancelRequest struct {
	ArquivoID string `json:"arquivo_id"`
}

// ArquivoProgressoReport relata progresso da transferência.
type ArquivoProgressoReport struct {
	ArquivoID string `json:"arquivo_id"`
	BytesEnviados int64 `json:"bytes_enviados"`
	TotalBytes  int64 `json:"total_bytes"`
	Percentual  float64 `json:"percentual"`
}

// ArquivoUploadOffer é enviado pelo controller para oferecer upload de arquivo.
type ArquivoUploadOffer struct {
	ArquivoID string `json:"arquivo_id"`
	Nome      string `json:"nome"`
	Tamanho   int64  `json:"tamanho"`
}

// ArquivoUploadAceite é a resposta do host aceitando o upload.
type ArquivoUploadAceite struct {
	ArquivoID string `json:"arquivo_id"`
	Aceito    bool   `json:"aceito"`
	Caminho   string `json:"caminho,omitempty"`
}

// ArquivoUploadChunk envia um chunk do arquivo para o host.
type ArquivoUploadChunk struct {
	ArquivoID string `json:"arquivo_id"`
	Offset    int64  `json:"offset"`
	Tamanho   int64  `json:"tamanho"`
	Dados     []byte `json:"dados"`
}

// ArquivoUploadConcluido sinaliza o fim do upload.
type ArquivoUploadConcluido struct {
	ArquivoID string `json:"arquivo_id"`
	Sucesso   bool   `json:"sucesso"`
	Mensagem  string `json:"mensagem,omitempty"`
}

// MonitorListaRequest solicita a lista de displays disponíveis no host.
type MonitorListaRequest struct{}

// MonitorListaResponse retorna a lista de displays do host.
type MonitorListaResponse struct {
	Monitores []DisplayInfo `json:"monitores"`
}

// DisplayInfo descreve um display/monitor disponível.
type DisplayInfo struct {
	ID      int    `json:"id"`
	Name    string `json:"name"`
	Ativo   bool   `json:"ativo"`
	Largura int    `json:"largura"`
	Altura  int    `json:"altura"`
}

// MonitorTrocarRequest solicita ao host que mude o monitor capturado.
type MonitorTrocarRequest struct {
	MonitorID int `json:"monitor_id"`
}

// MonitorTrocarResponse confirma a troca de monitor.
type MonitorTrocarResponse struct {
	MonitorID int    `json:"monitor_id"`
	Sucesso   bool   `json:"sucesso"`
	Mensagem  string `json:"mensagem,omitempty"`
}