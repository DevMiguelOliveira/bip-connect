//go:build windows

package capture

import (
	"bytes"
	"image/jpeg"
	"testing"
	"time"
)

func TestScreenCapturerDXGI(t *testing.T) {
	sc := NewScreenCapturer(0)
	defer sc.Close()

	t.Logf("Backend ativo: %s", sc.Backend())

	start := time.Now()
	frame, changed, err := sc.CaptureJPEG(55, 100)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("falha ao capturar primeiro quadro: %v", err)
	}
	if !changed || len(frame) == 0 {
		t.Fatalf("esperava primeiro quadro valido, obteve changed=%v bytes=%d", changed, len(frame))
	}

	cfg, err := jpeg.DecodeConfig(bytes.NewReader(frame))
	if err != nil {
		t.Fatalf("quadro retornado nao e um JPEG valido: %v", err)
	}

	t.Logf("Primeiro quadro: %dx%d | tamanho=%d KiB | tempo=%v",
		cfg.Width, cfg.Height, len(frame)/1024, elapsed.Round(time.Millisecond))

	if len(frame) > hardSCTPFrameBytes {
		t.Fatalf("quadro excedeu o limite seguro SCTP: %d bytes", len(frame))
	}

	// Mede 5 iteracoes consecutivas para verificar latencia e deteccao de tela estatica.
	var sentCount int
	loopStart := time.Now()
	for i := 0; i < 5; i++ {
		f, ch, err := sc.CaptureJPEG(55, 50)
		if err != nil {
			t.Fatalf("erro na iteracao %d: %v", i, err)
		}
		if ch && len(f) > 0 {
			sentCount++
		}
	}
	t.Logf("5 iteracoes concluidas em %v | quadros com alteracao=%d/5",
		time.Since(loopStart).Round(time.Millisecond), sentCount)
}