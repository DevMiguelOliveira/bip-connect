package main

import (
	"log/slog"
	"os"
	"runtime"
)

func main() {
	// Cria o nosso "diário de bordo" escrevendo direto no terminal
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Primeira mensagem oficial do agente
	slog.Info("BIP CONNECT acordou!",
		"versao", "0.1.0",
		"sistema", runtime.GOOS,
	)
}