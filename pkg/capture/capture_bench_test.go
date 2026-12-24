package capture

import (
	"image"
	"image/color"
	"math/rand/v2"
	"testing"
)

// desktopFrame gera um quadro 1920x1080 parecido com uma area de trabalho:
// fundo liso, janelas com barra de titulo e linhas de "texto".
func desktopFrame() *image.RGBA {
	const w, h = 1920, 1080
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	fill := func(r image.Rectangle, c color.RGBA) {
		for y := r.Min.Y; y < r.Max.Y; y++ {
			for x := r.Min.X; x < r.Max.X; x++ {
				img.SetRGBA(x, y, c)
			}
		}
	}
	fill(img.Bounds(), color.RGBA{R: 0, G: 90, B: 158, A: 255})
	fill(image.Rect(0, h-48, w, h), color.RGBA{R: 32, G: 32, B: 32, A: 255})

	rng := rand.New(rand.NewPCG(1, 2))
	windows := []image.Rectangle{
		image.Rect(80, 60, 1100, 760),
		image.Rect(700, 300, 1800, 980),
	}
	for _, win := range windows {
		fill(win, color.RGBA{R: 250, G: 250, B: 250, A: 255})
		fill(image.Rect(win.Min.X, win.Min.Y, win.Max.X, win.Min.Y+32), color.RGBA{R: 225, G: 225, B: 230, A: 255})
		for y := win.Min.Y + 48; y+12 < win.Max.Y; y += 20 {
			x := win.Min.X + 16
			end := win.Max.X - 16 - rng.IntN(300)
			for x < end {
				word := 20 + rng.IntN(60)
				fill(image.Rect(x, y, min(x+word, end), y+12), color.RGBA{R: 40, G: 40, B: 40, A: 255})
				x += word + 8
			}
		}
	}
	return img
}

// noiseFrame gera um quadro 1920x1080 de ruido, que nao cabe no teto do
// DataChannel na qualidade pedida e forca as recodificacoes em qualidade menor.
func noiseFrame() *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, 1920, 1080))
	rng := rand.New(rand.NewPCG(3, 4))
	for i := range img.Pix {
		img.Pix[i] = uint8(rng.UintN(256))
	}
	return img
}

func benchmarkEncodeAdaptiveJPEG(b *testing.B, img *image.RGBA) {
	sc := &ScreenCapturer{}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		frame, err := sc.encodeAdaptiveJPEG(img, 55)
		if err != nil {
			b.Fatal(err)
		}
		if len(frame) == 0 {
			b.Fatal("quadro vazio")
		}
	}
}

func BenchmarkEncodeAdaptiveJPEG(b *testing.B) {
	b.Run("desktop_1080p", func(b *testing.B) {
		benchmarkEncodeAdaptiveJPEG(b, desktopFrame())
	})
	b.Run("noise_1080p", func(b *testing.B) {
		benchmarkEncodeAdaptiveJPEG(b, noiseFrame())
	})
}
