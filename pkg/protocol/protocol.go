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