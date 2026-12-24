package capture

import (
	"bytes"
	"fmt"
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

func benchmarkEncodeAdaptiveJPEG(b *testing.B, img *image.RGBA, quality int) {
	sc := &ScreenCapturer{}
	b.ReportAllocs()
	b.ResetTimer()
	var lastFrame []byte
	for b.Loop() {
		frame, err := sc.encodeAdaptiveJPEG(img, quality)
		if err != nil {
			b.Fatal(err)
		}
		if len(frame) == 0 {
			b.Fatal("quadro vazio")
		}
		lastFrame = frame
	}
	b.StopTimer()
	decoded, _, err := image.Decode(bytes.NewReader(lastFrame))
	if err != nil {
		b.Fatal(err)
	}
	var squaredError uint64
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			r, g, blue, _ := decoded.At(x, y).RGBA()
			i := y*img.Stride + x*4
			dr := int64(r>>8) - int64(img.Pix[i])
			dg := int64(g>>8) - int64(img.Pix[i+1])
			db := int64(blue>>8) - int64(img.Pix[i+2])
			squaredError += uint64(dr*dr + dg*dg + db*db)
		}
	}
	pixels := img.Bounds().Dx() * img.Bounds().Dy() * 3
	b.ReportMetric(float64(len(lastFrame)), "bytes/frame")
	b.ReportMetric(float64(squaredError)/float64(pixels), "mse/rgb")
}

func BenchmarkEncodeAdaptiveJPEG(b *testing.B) {
	b.Run("desktop_1080p", func(b *testing.B) {
		benchmarkEncodeAdaptiveJPEG(b, desktopFrame(), 55)
	})
	b.Run("noise_1080p", func(b *testing.B) {
		benchmarkEncodeAdaptiveJPEG(b, noiseFrame(), 55)
	})
}

// BenchmarkEncodeAdaptiveJPEGQuality mede o custo e o tamanho produzido em
// níveis de qualidade úteis para calibrar o fluxo de tela sem alterar o padrão.
func BenchmarkEncodeAdaptiveJPEGQuality(b *testing.B) {
	for _, scenario := range []struct {
		name  string
		frame func() *image.RGBA
	}{
		{name: "desktop_1080p", frame: desktopFrame},
		{name: "noise_1080p", frame: noiseFrame},
	} {
		for _, quality := range []int{35, 55, 75} {
			b.Run(fmt.Sprintf("%s/q%d", scenario.name, quality), func(b *testing.B) {
				benchmarkEncodeAdaptiveJPEG(b, scenario.frame(), quality)
			})
		}
	}
}
