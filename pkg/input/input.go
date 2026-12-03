//go:build windows

package input

import (
	"log/slog"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/lxn/win"
)

const (
	mouseEventFMove       = 0x0001
	mouseEventFLeftDown   = 0x0002
	mouseEventFLeftUp     = 0x0004
	mouseEventFRightDown  = 0x0008
	mouseEventFRightUp    = 0x0010
	mouseEventFMiddleDown = 0x0020
	mouseEventFMiddleUp   = 0x0040
	mouseEventFWheel      = 0x0800
	mouseEventFAbsolute   = 0x8000

	keyEventFKeyDown  = 0x0000
	keyEventFKeyUp    = 0x0002
	keyEventFScanCode = 0x0008
	keyEventFUnicode  = 0x0004
)

type mouseInput struct {
	dx          int32
	dy          int32
	mouseData   uint32
	flags       uint32
	time        uint32
	dwExtraInfo uintptr
}

type keybdInput struct {
	wVk         uint16
	wScan       uint16
	dwFlags     uint32
	time        uint32
	dwExtraInfo uintptr
}

type hardwareInput struct {
	uMsg    uint32
	wParamL uint16
	wParamH uint16
}

type inputUnion struct {
	mi mouseInput
	ki keybdInput
	hi hardwareInput
}

type input struct {
	Type uint32
	U    inputUnion
	_    [4]byte
}

var (
	procSendInput = syscall.NewLazyDLL("user32.dll").NewProc("SendInput")
)

func sendInput(inputs []input) (uint32, error) {
	if len(inputs) == 0 {
		return 0, nil
	}
	size := unsafe.Sizeof(input{})
	ret, _, err := procSendInput.Call(
		uintptr(len(inputs)),
		uintptr(unsafe.Pointer(&inputs[0])),
		size)
	if ret == 0 {
		return 0, err
	}
	return uint32(ret), nil
}

func normalizeCoordinate(value float64, max int32) int32 {
	if max <= 0 {
		return 0
	}
	v := int32(value * float64(max) * 65535 / float64(max-1))
	if v < 0 {
		v = 0
	}
	if v > 65535 {
		v = 65535
	}
	return v
}

// MoverMouse move o cursor para coordenadas normalizadas [0.0, 1.0].
func MoverMouse(x, y float64) {
	screenW := win.GetSystemMetrics(win.SM_CXSCREEN)
	screenH := win.GetSystemMetrics(win.SM_CYSCREEN)
	inputs := []input{
		{
			Type: win.INPUT_MOUSE,
			U: inputUnion{
				mi: mouseInput{
					dx:    normalizeCoordinate(x, screenW),
					dy:    normalizeCoordinate(y, screenH),
					flags: mouseEventFMove | mouseEventFAbsolute,
				},
			},
		},
	}
	if _, err := sendInput(inputs); err != nil {
		slog.Warn("falha ao mover mouse", "erro", err)
	}
}

// PressionarMouse pressiona um botão do mouse ("left", "right", "middle").
func PressionarMouse(botao string) {
	flags := mouseButtonDownFlags(botao)
	if flags == 0 {
		slog.Warn("botão de mouse desconhecido", "botao", botao)
		return
	}
	inputs := []input{
		{
			Type: win.INPUT_MOUSE,
			U: inputUnion{
				mi: mouseInput{flags: flags},
			},
		},
	}
	if _, err := sendInput(inputs); err != nil {
		slog.Warn("falha ao pressionar botão do mouse", "botao", botao, "erro", err)
	}
}

// SoltarMouse solta um botão do mouse ("left", "right", "middle").
func SoltarMouse(botao string) {
	flags := mouseButtonUpFlags(botao)
	if flags == 0 {
		slog.Warn("botão de mouse desconhecido", "botao", botao)
		return
	}
	inputs := []input{
		{
			Type: win.INPUT_MOUSE,
			U: inputUnion{
				mi: mouseInput{flags: flags},
			},
		},
	}
	if _, err := sendInput(inputs); err != nil {
		slog.Warn("falha ao soltar botão do mouse", "botao", botao, "erro", err)
	}
}

// ClicarEsquerdo executa um clique esquerdo completo (pressione + solte).
func ClicarEsquerdo() {
	inputs := []input{
		{Type: win.INPUT_MOUSE, U: inputUnion{mi: mouseInput{flags: mouseEventFLeftDown}}},
		{Type: win.INPUT_MOUSE, U: inputUnion{mi: mouseInput{flags: mouseEventFLeftUp}}},
	}
	if _, err := sendInput(inputs); err != nil {
		slog.Warn("falha ao clicar esquerdo", "erro", err)
	}
}

// ClicarDireito executa um clique direito completo (pressione + solte).
func ClicarDireito() {
	inputs := []input{
		{Type: win.INPUT_MOUSE, U: inputUnion{mi: mouseInput{flags: mouseEventFRightDown}}},
		{Type: win.INPUT_MOUSE, U: inputUnion{mi: mouseInput{flags: mouseEventFRightUp}}},
	}
	if _, err := sendInput(inputs); err != nil {
		slog.Warn("falha ao clicar direito", "erro", err)
	}
}

// RolarMouse roda a roda do mouse. delta positivo rola para cima, negativo para baixo.
func RolarMouse(delta int) {
	inputs := []input{
		{
			Type: win.INPUT_MOUSE,
			U: inputUnion{
				mi: mouseInput{
					flags:     mouseEventFWheel,
					mouseData: uint32(delta * 120),
				},
			},
		},
	}
	if _, err := sendInput(inputs); err != nil {
		slog.Warn("falha ao rolar mouse", "delta", delta, "erro", err)
	}
}

// EventoTecla envia um evento de teclado (pressionar ou soltar).
func EventoTecla(tecla string, down, ctrl, alt, meta bool) {
	vk := virtualKey(tecla)
	if vk == 0 {
		if !down {
			return
		}
		if !ctrl && !alt && !meta {
			if inputs := unicodeKeyInputs(tecla); len(inputs) > 0 {
				if _, err := sendInput(inputs); err != nil {
					slog.Warn("falha ao enviar tecla Unicode", "tecla", tecla, "erro", err)
				}
				return
			}
		}
		slog.Warn("tecla não mapeada", "tecla", tecla)
		return
	}

	// Envia modificadores pressionados primeiro, se necessário.
	var inputs []input
	if ctrl {
		inputs = append(inputs, keyInput(win.VK_CONTROL, keyEventFKeyDown))
	}
	if alt {
		inputs = append(inputs, keyInput(win.VK_MENU, keyEventFKeyDown))
	}
	if meta {
		inputs = append(inputs, keyInput(win.VK_LWIN, keyEventFKeyDown))
	}

	// Envia a tecla principal.
	flag := uint32(keyEventFKeyDown)
	if !down {
		flag = keyEventFKeyUp
	}
	inputs = append(inputs, keyInput(vk, flag))

	// Solta modificadores na ordem inversa (só se a tecla principal for soltar).
	if !down {
		if meta {
			inputs = append(inputs, keyInput(win.VK_LWIN, keyEventFKeyUp))
		}
		if alt {
			inputs = append(inputs, keyInput(win.VK_MENU, keyEventFKeyUp))
		}
		if ctrl {
			inputs = append(inputs, keyInput(win.VK_CONTROL, keyEventFKeyUp))
		}
	}

	if _, err := sendInput(inputs); err != nil {
		slog.Warn("falha ao enviar evento de teclado", "tecla", tecla, "down", down, "erro", err)
	}
}

// DigitarTecla pressiona e solta uma tecla rapidamente.
func DigitarTecla(tecla string) {
	vk := virtualKey(tecla)
	if vk == 0 {
		if inputs := unicodeKeyInputs(tecla); len(inputs) > 0 {
			if _, err := sendInput(inputs); err != nil {
				slog.Warn("falha ao digitar tecla Unicode", "tecla", tecla, "erro", err)
			}
			return
		}
		slog.Warn("tecla não mapeada para digitação", "tecla", tecla)
		return
	}
	inputs := []input{
		keyInput(vk, keyEventFKeyDown),
		keyInput(vk, keyEventFKeyUp),
	}
	if _, err := sendInput(inputs); err != nil {
		slog.Warn("falha ao digitar tecla", "tecla", tecla, "erro", err)
	}
}

func unicodeKeyInputs(text string) []input {
	codeUnits := utf16.Encode([]rune(text))
	inputs := make([]input, 0, len(codeUnits)*2)
	for _, codeUnit := range codeUnits {
		key := input{
			Type: win.INPUT_KEYBOARD,
			U: inputUnion{
				ki: keybdInput{wScan: codeUnit, dwFlags: keyEventFUnicode},
			},
		}
		inputs = append(inputs, key)
		key.U.ki.dwFlags |= keyEventFKeyUp
		inputs = append(inputs, key)
	}
	return inputs
}

func keyInput(vk uint16, flags uint32) input {
	return input{
		Type: win.INPUT_KEYBOARD,
		U: inputUnion{
			ki: keybdInput{
				wVk:     vk,
				dwFlags: flags,
			},
		},
	}
}

func mouseButtonDownFlags(botao string) uint32 {
	switch strings.ToLower(botao) {
	case "left", "esquerdo":
		return mouseEventFLeftDown
	case "right", "direito":
		return mouseEventFRightDown
	case "middle", "meio":
		return mouseEventFMiddleDown
	default:
		return 0
	}
}

func mouseButtonUpFlags(botao string) uint32 {
	switch strings.ToLower(botao) {
	case "left", "esquerdo":
		return mouseEventFLeftUp
	case "right", "direito":
		return mouseEventFRightUp
	case "middle", "meio":
		return mouseEventFMiddleUp
	default:
		return 0
	}
}

// virtualKey mapeia nomes de teclas para códigos virtuais do Windows.
func virtualKey(tecla string) uint16 {
	switch strings.ToLower(tecla) {
	case "":
		return 0
	case "enter":
		return win.VK_RETURN
	case "tab":
		return win.VK_TAB
	case "escape", "esc":
		return win.VK_ESCAPE
	case "space", " ":
		return win.VK_SPACE
	case "backspace":
		return win.VK_BACK
	case "delete":
		return win.VK_DELETE
	case "insert":
		return win.VK_INSERT
	case "home":
		return win.VK_HOME
	case "end":
		return win.VK_END
	case "pageup":
		return win.VK_PRIOR
	case "pagedown":
		return win.VK_NEXT
	case "arrowup", "up":
		return win.VK_UP
	case "arrowdown", "down":
		return win.VK_DOWN
	case "arrowleft", "left":
		return win.VK_LEFT
	case "arrowright", "right":
		return win.VK_RIGHT
	case "f1":
		return win.VK_F1
	case "f2":
		return win.VK_F2
	case "f3":
		return win.VK_F3
	case "f4":
		return win.VK_F4
	case "f5":
		return win.VK_F5
	case "f6":
		return win.VK_F6
	case "f7":
		return win.VK_F7
	case "f8":
		return win.VK_F8
	case "f9":
		return win.VK_F9
	case "f10":
		return win.VK_F10
	case "f11":
		return win.VK_F11
	case "f12":
		return win.VK_F12
	case "ctrl", "control":
		return win.VK_CONTROL
	case "alt":
		return win.VK_MENU
	case "shift":
		return win.VK_SHIFT
	case "win", "meta":
		return win.VK_LWIN
	case "capslock":
		return win.VK_CAPITAL
	case "numlock":
		return win.VK_NUMLOCK
	case "printscreen":
		return win.VK_SNAPSHOT
	case "scrolllock":
		return win.VK_SCROLL
	case "pause":
		return win.VK_PAUSE
	case "cmd", "command":
		return win.VK_LWIN
	default:
		if len(tecla) == 1 {
			r := []rune(tecla)[0]
			if r >= 'a' && r <= 'z' {
				return uint16(r - 'a' + 'A')
			}
			if r >= 'A' && r <= 'Z' {
				return uint16(r)
			}
			if r >= '0' && r <= '9' {
				return uint16(r)
			}
		}
		return 0
	}
}
