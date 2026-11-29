package capture

import (
	"bytes"
	"fmt"
	"image/jpeg"

	"github.com/kbinani/screenshot"
)

// CapturarTelaJPEG tira uma foto do monitor principal e devolve
// os bytes já comprimidos em formato JPEG (prontos para salvar ou enviar na rede).
func CapturarTelaJPEG(qualidade int) ([]byte, error) {
	// 1. Confere se existe pelo menos um monitor ligado
	if screenshot.NumActiveDisplays() == 0 {
		return nil, fmt.Errorf("nenhum monitor ativo encontrado")
	}

	// 2. Pega o tamanho (largura e altura) do monitor principal (índice 0)
	limites := screenshot.GetDisplayBounds(0)

	// 3. Tira a "foto" da tela dentro desse tamanho
	imagem, err := screenshot.CaptureRect(limites)
	if err != nil {
		return nil, fmt.Errorf("erro ao capturar a tela: %w", err)
	}

	// 4. "Dobra" (comprime) a foto para JPEG dentro de um espaço na memória (buffer)
	var buffer bytes.Buffer
	opcoes := &jpeg.Options{Quality: qualidade}
	if err := jpeg.Encode(&buffer, imagem, opcoes); err != nil {
		return nil, fmt.Errorf("erro ao comprimir imagem para JPEG: %w", err)
	}

	return buffer.Bytes(), nil
}