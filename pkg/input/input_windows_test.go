package input

import (
	"testing"

	"github.com/lxn/win"
)

func TestUnicodeKeyInputsEmitsUTF16DownUpPairs(t *testing.T) {
	inputs := unicodeKeyInputs("é😀")
	wantCodeUnits := []uint16{0x00e9, 0xd83d, 0xde00}
	if len(inputs) != len(wantCodeUnits)*2 {
		t.Fatalf("got %d input events, want %d", len(inputs), len(wantCodeUnits)*2)
	}

	for i, codeUnit := range wantCodeUnits {
		down := inputs[i*2]
		up := inputs[i*2+1]
		if down.Type != win.INPUT_KEYBOARD || down.U.ki.wScan != codeUnit || down.U.ki.dwFlags != keyEventFUnicode {
			t.Errorf("down event %d = %#v, want UTF-16 unit %#x", i, down, codeUnit)
		}
		if up.Type != win.INPUT_KEYBOARD || up.U.ki.wScan != codeUnit || up.U.ki.dwFlags != keyEventFUnicode|keyEventFKeyUp {
			t.Errorf("up event %d = %#v, want key-up for UTF-16 unit %#x", i, up, codeUnit)
		}
	}
}

func TestUnicodeKeyInputsEmptyText(t *testing.T) {
	if inputs := unicodeKeyInputs(""); len(inputs) != 0 {
		t.Fatalf("got %d input events for empty text, want none", len(inputs))
	}
}
