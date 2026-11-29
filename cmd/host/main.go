package main

import (
	"log/slog"
	"os"
	"runtime"

	"github.com/DevMiguelOliveira/bip-connect/pkg/capture"
)

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	slog.Info("BIP CONNECT acordou!",
		"versao", "0.1.0",
		"sistema", runtime.GOOS,
	)

	// Pede para o nosso pacote de captura tirar uma foto com qualidade 60
	fotoBytes, err := capture.CapturarTelaJPEG(60)
	if err != nil {
		slog.Error("falha ao tirar foto da tela", "erro", err)
		os.Exit(1)
	}

	// Salva a foto num arquivo para a gente conferir com os próprios olhos
	nomeArquivo := "teste_tela.jpg"
	if err := os.WriteFile(nomeArquivo, fotoBytes, 0644); err != nil {
		slog.Error("falha ao salvar arquivo da foto", "erro", err)
		os.Exit(1)
	}

	slog.Info("foto da tela capturada com sucesso!",
		"arquivo", nomeArquivo,
		"tamanho_kb", len(fotoBytes)/1024,
	)
}