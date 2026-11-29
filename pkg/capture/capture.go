package capture

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"log/slog"
	"time"

	"github.com/kbinani/screenshot"
)

const (
	maxSCTPFrameBytes   = 200 * 1024
	hardSCTPFrameBytes  = 240 * 1024
	dxgiReinitInterval  = 2 * time.Second
	gdiFallbackInterval = 125 * time.Millisecond
)

// ScreenCapturer gerencia a captura de tela priorizando DXGI Desktop Duplication
// com recuperacao automatica de ACCESS_LOST e fallback transparente para GDI.
type ScreenCapturer struct {
	dxgi               *dxgiCapturer
	dxgiDisabled       bool
	lastDXGIRetry      time.Time
	sentFirstFrame     bool
	lastGDIFrameTime   time.Time
	jpegBuf            bytes.Buffer
}

// NewScreenCapturer inicializa o capturador tentando DXGI primeiro e recuando para GDI se necessario.
func NewScreenCapturer() *ScreenCapturer {
	sc := &ScreenCapturer{}
	if dxgi, err := newDXGICapturer(0); err == nil {
		sc.dxgi = dxgi
		slog.Info("captura de tela inicializada", "backend", "dxgi")
	} else {
		sc.lastDXGIRetry = time.Now()
		slog.Warn("DXGI indisponivel na inicializacao; operando em fallback GDI", "erro", err)
	}
	return sc
}

// Backend retorna o motor de captura atualmente ativo ("dxgi" ou "gdi").
func (s *ScreenCapturer) Backend() string {
	if s.dxgi != nil {
		return "dxgi"
	}
	return "gdi"
}

// CaptureJPEG captura um quadro atualizado e retorna os bytes JPEG prontos para envio no DataChannel.
// Quando changed == false, a tela nao sofreu alteracoes visuais e nenhum frame precisa ser transmitido.
func (s *ScreenCapturer) CaptureJPEG(quality int, timeoutMs uint32) ([]byte, bool, error) {
	if s.dxgi == nil && !s.dxgiDisabled && time.Since(s.lastDXGIRetry) >= dxgiReinitInterval {
		s.lastDXGIRetry = time.Now()
		if dxgi, err := newDXGICapturer(0); err == nil {
			s.dxgi = dxgi
			slog.Info("captura de tela restaurada para DXGI")
		}
	}

	if s.dxgi != nil {
		img, changed, err := s.dxgi.AcquireFrame(timeoutMs)
		if err == nil {
			if !changed {
				// Garante envio imediato de um quadro inicial mesmo se o desktop estiver estatico.
				if !s.sentFirstFrame {
					return s.captureGDIFallback(quality)
				}
				return nil, false, nil
			}
			frame, encErr := s.encodeAdaptiveJPEG(img, quality)
			if encErr != nil {
				return nil, false, encErr
			}
			s.sentFirstFrame = true
			return frame, true, nil
		}

		if errors.Is(err, errDXGIUnsupportedFmt) {
			slog.Warn("monitor com formato nao suportado pelo DXGI; fixando fallback GDI", "erro", err)
			s.dxgi.Close()
			s.dxgi = nil
			s.dxgiDisabled = true
			return s.captureGDIFallback(quality)
		}

		if errors.Is(err, errDXGIAccessLost) {
			slog.Warn("sessao DXGI perdida (troca de resolucao, bloqueio ou UAC); reinicializando")
		} else {
			slog.Warn("erro na captura DXGI; recuando temporariamente para GDI", "erro", err)
		}

		s.dxgi.Close()
		s.dxgi = nil
		s.lastDXGIRetry = time.Now()
	}

	return s.captureGDIFallback(quality)
}

func (s *ScreenCapturer) captureGDIFallback(quality int) ([]byte, bool, error) {
	if s.sentFirstFrame {
		elapsed := time.Since(s.lastGDIFrameTime)
		if elapsed < gdiFallbackInterval {
			time.Sleep(gdiFallbackInterval - elapsed)
		}
	}

	img, err := screenshot.CaptureDisplay(0)
	if err != nil {
		return nil, false, err
	}

	frame, err := s.encodeAdaptiveJPEG(img, quality)
	if err != nil {
		return nil, false, err
	}

	s.sentFirstFrame = true
	s.lastGDIFrameTime = time.Now()
	return frame, true, nil
}

// Codifica a imagem ja em memoria reduzindo a qualidade caso exceda o teto seguro do DataChannel (~256 KiB).
func (s *ScreenCapturer) encodeAdaptiveJPEG(img image.Image, quality int) ([]byte, error) {
	qualities := []int{quality, 30, 18}
	for i, q := range qualities {
		if i > 0 && q >= quality {
			continue
		}
		s.jpegBuf.Reset()
		if err := jpeg.Encode(&s.jpegBuf, img, &jpeg.Options{Quality: q}); err != nil {
			return nil, err
		}
		if s.jpegBuf.Len() <= maxSCTPFrameBytes || (i == len(qualities)-1 && s.jpegBuf.Len() <= hardSCTPFrameBytes) {
			break
		}
	}

	out := make([]byte, s.jpegBuf.Len())
	copy(out, s.jpegBuf.Bytes())
	return out, nil
}

// Close libera os recursos Direct3D 11 e DXGI associados ao capturador.
func (s *ScreenCapturer) Close() {
	if s.dxgi != nil {
		s.dxgi.Close()
		s.dxgi = nil
	}
}

// CapturarTelaJPEG mantem compatibilidade para capturas pontuais fora de sessoes continuas.
func CapturarTelaJPEG(qualidade int) ([]byte, error) {
	img, err := screenshot.CaptureDisplay(0)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: qualidade}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}