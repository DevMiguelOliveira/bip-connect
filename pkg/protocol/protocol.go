package protocol

import "encoding/json"

// EventoInput é o bilhetinho de controle de mouse e teclado.
type EventoInput struct {
	Tipo  string  `json:"tipo"`  // "mover", "clicar_esquerdo", "clicar_direito" ou "tecla"
	X     float64 `json:"x"`     // 0.0 até 1.0
	Y     float64 `json:"y"`     // 0.0 até 1.0
	Tecla string  `json:"tecla"` // Ex: "a", "ç", "Enter"
}

// MensagemSinal é o bilhetinho trocado através do Cupido (cmd/signal)
// para os dois PCs se apresentarem e fecharem o túnel WebRTC.
type MensagemSinal struct {
	De    string          `json:"de"`
	Para  string          `json:"para"`
	Tipo  string          `json:"tipo"`  // "offer", "answer" ou "ice"
	Dados json.RawMessage `json:"dados"`
}