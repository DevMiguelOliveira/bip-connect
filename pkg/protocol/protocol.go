package protocol

// EventoMouse é o "bilhetinho" que o técnico manda quando mexe ou clica no mouse.
// X e Y vão de 0.0 (começo da tela) até 1.0 (final da tela).
type EventoMouse struct {
	Tipo string  `json:"tipo"` // "mover", "clicar_esquerdo" ou "clicar_direito"
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
}