package protocol

// EventoInput é o "bilhetinho" que o técnico manda para controlar mouse ou teclado.
type EventoInput struct {
	Tipo  string  `json:"tipo"`  // "mover", "clicar_esquerdo", "clicar_direito" ou "tecla"
	X     float64 `json:"x"`     // 0.0 até 1.0 (usado no mouse)
	Y     float64 `json:"y"`     // 0.0 até 1.0 (usado no mouse)
	Tecla string  `json:"tecla"` // Ex: "a", "ç", "Enter", "Backspace" (usado no teclado)
}
