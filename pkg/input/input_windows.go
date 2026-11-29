package input

import (
	"syscall"
	"unsafe"
)

var (
	user32        = syscall.NewLazyDLL("user32.dll")
	procSendInput = user32.NewProc("SendInput")
)

const (
	inputMouse    = 0
	inputKeyboard = 1

	mouseEventMove       = 0x0001
	mouseEventLeftDown   = 0x0002
	mouseEventLeftUp     = 0x0004
	mouseEventRightDown  = 0x0008
	mouseEventRightUp    = 0x0010
	mouseEventMiddleDown = 0x0020
	mouseEventMiddleUp   = 0x0040
	mouseEventWheel      = 0x0800
	mouseEventAbsolute   = 0x8000

	keyEventExtendedKey = 0x0001
	keyEventKeyUp       = 0x0002
	keyEventUnicode     = 0x0004
)

// Layout compatível com a union INPUT da Win32 API em arquitetura amd64 (40 bytes).
type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type mouseEvent struct {
	inputType uint32
	mi        mouseInput
}

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
	pad         [8]byte
}

type keybdEvent struct {
	inputType uint32
	ki        keybdInput
}

func sendMouse(mi mouseInput) {
	ev := mouseEvent{inputType: inputMouse, mi: mi}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
}

func sendKey(ki keybdInput) {
	ev := keybdEvent{inputType: inputKeyboard, ki: ki}
	_, _, _ = procSendInput.Call(1, uintptr(unsafe.Pointer(&ev)), unsafe.Sizeof(ev))
}

func clampNormalized(v float64) float64 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// MoverMouse posiciona o cursor em coordenadas normalizadas [0.0, 1.0] no monitor primário.
func MoverMouse(x, y float64) {
	nx := int32(clampNormalized(x) * 65535)
	ny := int32(clampNormalized(y) * 65535)
	sendMouse(mouseInput{
		dx:      nx,
		dy:      ny,
		dwFlags: mouseEventMove | mouseEventAbsolute,
	})
}

// PressionarMouse envia o evento de pressionamento do botão especificado ("left", "right" ou "middle").
func PressionarMouse(botao string) {
	switch botao {
	case "left":
		sendMouse(mouseInput{dwFlags: mouseEventLeftDown})
	case "right":
		sendMouse(mouseInput{dwFlags: mouseEventRightDown})
	case "middle":
		sendMouse(mouseInput{dwFlags: mouseEventMiddleDown})
	}
}

// SoltarMouse envia o evento de liberação do botão especificado ("left", "right" ou "middle").
func SoltarMouse(botao string) {
	switch botao {
	case "left":
		sendMouse(mouseInput{dwFlags: mouseEventLeftUp})
	case "right":
		sendMouse(mouseInput{dwFlags: mouseEventRightUp})
	case "middle":
		sendMouse(mouseInput{dwFlags: mouseEventMiddleUp})
	}
}

// RolarMouse envia deslocamento vertical de scroll (positivo para cima, negativo para baixo).
func RolarMouse(delta int) {
	if delta == 0 {
		return
	}
	sendMouse(mouseInput{
		mouseData: uint32(int32(delta)),
		dwFlags:   mouseEventWheel,
	})
}

// ClicarEsquerdo executa clique completo do botão esquerdo.
func ClicarEsquerdo() {
	PressionarMouse("left")
	SoltarMouse("left")
}

// ClicarDireito executa clique completo do botão direito.
func ClicarDireito() {
	PressionarMouse("right")
	SoltarMouse("right")
}

var specialVirtualKeys = map[string]struct {
	vk       uint16
	extended bool
}{
	"Control":    {0x11, false},
	"Shift":      {0x10, false},
	"Alt":        {0x12, false},
	"Meta":       {0x5B, true},
	"Enter":      {0x0D, false},
	"Backspace":  {0x08, false},
	"Tab":        {0x09, false},
	"Escape":     {0x1B, false},
	" ":          {0x20, false},
	"CapsLock":   {0x14, false},
	"Delete":     {0x2E, true},
	"Insert":     {0x2D, true},
	"Home":       {0x24, true},
	"End":        {0x23, true},
	"PageUp":     {0x21, true},
	"PageDown":   {0x22, true},
	"ArrowLeft":  {0x25, true},
	"ArrowUp":    {0x26, true},
	"ArrowRight": {0x27, true},
	"ArrowDown":  {0x28, true},
	"F1":         {0x70, false},
	"F2":         {0x71, false},
	"F3":         {0x72, false},
	"F4":         {0x73, false},
	"F5":         {0x74, false},
	"F6":         {0x75, false},
	"F7":         {0x76, false},
	"F8":         {0x77, false},
	"F9":         {0x78, false},
	"F10":        {0x79, false},
	"F11":        {0x7A, false},
	"F12":        {0x7B, false},
}

// Converte letras e dígitos ASCII para seus respectivos Virtual Keys do Windows (usado com modificadores).
func asciiShortcutVK(key string) (uint16, bool) {
	if len(key) != 1 {
		return 0, false
	}
	b := key[0]
	if b >= 'a' && b <= 'z' {
		return uint16(b - 'a' + 'A'), true
	}
	if (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') {
		return uint16(b), true
	}
	return 0, false
}

// EventoTecla processa key_down ou key_up distinguindo teclas especiais, atalhos com modificadores e texto Unicode.
func EventoTecla(tecla string, pressed, ctrl, alt, meta bool) {
	if entry, ok := specialVirtualKeys[tecla]; ok {
		var flags uint32
		if entry.extended {
			flags |= keyEventExtendedKey
		}
		if !pressed {
			flags |= keyEventKeyUp
		}
		sendKey(keybdInput{wVk: entry.vk, dwFlags: flags})
		return
	}

	// Quando Ctrl, Alt ou Meta estão ativos, envia Virtual Key para garantir funcionamento de atalhos do Windows.
	if ctrl || alt || meta {
		if vk, ok := asciiShortcutVK(tecla); ok {
			var flags uint32
			if !pressed {
				flags |= keyEventKeyUp
			}
			sendKey(keybdInput{wVk: vk, dwFlags: flags})
			return
		}
	}

	// Caracteres imprimíveis sem modificador de comando usam Unicode atômico no key_down para preservar acentuação.
	if !pressed {
		return
	}
	runes := []rune(tecla)
	if len(runes) == 1 {
		ch := uint16(runes[0])
		sendKey(keybdInput{wScan: ch, dwFlags: keyEventUnicode})
		sendKey(keybdInput{wScan: ch, dwFlags: keyEventUnicode | keyEventKeyUp})
	}
}

// DigitarTecla mantém compatibilidade com eventos legados de clique único de tecla.
func DigitarTecla(tecla string) {
	EventoTecla(tecla, true, false, false, false)
	if _, isSpecial := specialVirtualKeys[tecla]; isSpecial {
		EventoTecla(tecla, false, false, false, false)
	}
}