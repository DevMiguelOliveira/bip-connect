package input

import (
	"syscall"
	"unsafe"
)

// Conecta direto na biblioteca oficial de janelas e mouse do Windows
var (
	user32        = syscall.NewLazyDLL("user32.dll")
	procSendInput = user32.NewProc("SendInput")
)

const (
	inputMouse          = 0
	mouseEventMove      = 0x0001
	mouseEventLeftDown  = 0x0002
	mouseEventLeftUp    = 0x0004
	mouseEventRightDown = 0x0008
	mouseEventRightUp   = 0x0010
	mouseEventAbsolute  = 0x8000
)

type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type inputEvent struct {
	inputType uint32
	mi        mouseInput
}

func enviarEvento(mi mouseInput) {
	ev := inputEvent{inputType: inputMouse, mi: mi}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
}

// MoverMouse coloca a seta na posição proporcional (0.0 até 1.0) da tela.
func MoverMouse(xRel, yRel float64) {
	// Trava de segurança: garante que o número fique entre 0.0 e 1.0
	if xRel < 0 { xRel = 0 } else if xRel > 1 { xRel = 1 }
	if yRel < 0 { yRel = 0 } else if yRel > 1 { yRel = 1 }

	// O Windows usa uma régua de 0 até 65535 para mapear a tela inteira
	enviarEvento(mouseInput{
		dx:      int32(xRel * 65535),
		dy:      int32(yRel * 65535),
		dwFlags: mouseEventMove | mouseEventAbsolute,
	})
}

// ClicarEsquerdo aperta e solta o botão esquerdo do mouse.
func ClicarEsquerdo() {
	enviarEvento(mouseInput{dwFlags: mouseEventLeftDown})
	enviarEvento(mouseInput{dwFlags: mouseEventLeftUp})
}

// ClicarDireito aperta e solta o botão direito do mouse.
func ClicarDireito() {
	enviarEvento(mouseInput{dwFlags: mouseEventRightDown})
	enviarEvento(mouseInput{dwFlags: mouseEventRightUp})
}

const (
	inputKeyboard      = 1
	keyEventKeyUp      = 0x0002
	keyEventUnicode    = 0x0004
)

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
	pad         [8]byte // Mantém o mesmo tamanho (40 bytes) que o Windows exige em 64-bit
}

type keybdEvent struct {
	inputType uint32
	ki        keybdInput
}

func enviarTecla(ki keybdInput) {
	ev := keybdEvent{inputType: inputKeyboard, ki: ki}
	procSendInput.Call(1, uintptr(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
}

// DigitarTecla aperta e solta uma tecla especial ou uma letra/acento (Unicode).
func DigitarTecla(tecla string) {
	// 1. Teclas especiais mais usadas no suporte
	teclasEspeciais := map[string]uint16{
		"Enter":     0x0D,
		"Backspace": 0x08,
		"Tab":       0x09,
		"Escape":    0x1B,
		"Delete":    0x2E,
		"ArrowUp":   0x26,
		"ArrowDown": 0x28,
		"ArrowLeft": 0x25,
		"ArrowRight": 0x27,
	}

	if codigo, ok := teclasEspeciais[tecla]; ok {
		enviarTecla(keybdInput{wVk: codigo})
		enviarTecla(keybdInput{wVk: codigo, dwFlags: keyEventKeyUp})
		return
	}

	// 2. Se for 1 caractere normal (letra, número, espaço, acento como "ç" ou "ã")
	runes := []rune(tecla)
	if len(runes) == 1 {
		caractere := uint16(runes[0])
		enviarTecla(keybdInput{wScan: caractere, dwFlags: keyEventUnicode})
		enviarTecla(keybdInput{wScan: caractere, dwFlags: keyEventUnicode | keyEventKeyUp})
	}
}