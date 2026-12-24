//go:build !windows

package capture

import (
	"errors"
	"image"
)

// DXGI Desktop Duplication so existe no Windows. Fora dele o pacote compila com
// este stub, que sempre falha e deixa ScreenCapturer no caminho GDI; isso permite
// testar e medir a codificacao JPEG no Linux.

var (
	errDXGIAccessLost     = errors.New("dxgi: acesso a duplicacao perdido")
	errDXGIUnsupportedFmt = errors.New("dxgi: formato de superficie nao suportado (ex: HDR)")
	errDXGIUnavailable    = errors.New("dxgi: disponivel apenas no Windows")
)

type dxgiCapturer struct{}

func newDXGICapturer(uint32) (*dxgiCapturer, error) {
	return nil, errDXGIUnavailable
}

func (d *dxgiCapturer) AcquireFrame(uint32) (*image.RGBA, bool, error) {
	return nil, false, errDXGIUnavailable
}

func (d *dxgiCapturer) Close() {}
