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