package main

import (
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/capture"
	"github.com/gorilla/websocket"
)

// O "upgrader" é o porteiro que transforma uma visita normal do navegador
// em uma ligação aberta (WebSocket).
var upgrader = websocket.Upgrader{
	// Permite conexões vindas de outros PCs na sua rede local (ex: seu notebook)
	CheckOrigin: func(r *http.Request) bool { return true },
}

// Uma paginazinha HTML bem simples só para visualizarmos o vídeo no navegador agora
const paginaTesteHTML = `<!DOCTYPE html>
<html lang="pt-BR">
<head>
  <meta charset="UTF-8">
  <title>BIP CONNECT — Teste ao Vivo</title>
  <style>
    body { margin: 0; background: #111; display: flex; justify-content: center; align-items: center; height: 100vh; }
    img { max-width: 100%; max-height: 100%; object-fit: contain; }
  </style>
</head>
<body>
  <img id="tela" alt="Aguardando vídeo..." />
  <script>
    const img = document.getElementById("tela");
    const ws = new WebSocket("ws://" + location.host + "/ws");
    ws.binaryType = "blob";

    let urlAnterior = null;
    ws.onmessage = (evento) => {
      const novaUrl = URL.createObjectURL(evento.data);
      img.src = novaUrl;
      // Limpa a foto antiga da memória do navegador para não travar o PC
      if (urlAnterior) URL.revokeObjectURL(urlAnterior);
      urlAnterior = novaUrl;
    };
  </script>
</body>
</html>`

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	// Rota 1: entrega a paginazinha de visualização
	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(paginaTesteHTML))
	})

	// Rota 2: abre o "cano" WebSocket que envia 8 fotos por segundo
	http.HandleFunc("/ws", transmitirTela)

	porta := ":8080"
	slog.Info("BIP CONNECT transmitindo na rede local!",
		"endereco_local", "http://localhost"+porta,
	)

	// Inicia o servidor e fica escutando conexões
	if err := http.ListenAndServe(porta, nil); err != nil {
		slog.Error("erro ao iniciar servidor", "erro", err)
		os.Exit(1)
	}
}

func transmitirTela(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("falha ao abrir WebSocket", "erro", err)
		return
	}
	defer conn.Close()

	slog.Info("técnico conectou!", "ip", r.RemoteAddr)

	// Reloginho que bate a cada 125 milissegundos (1000 / 125 = 8 fotos por segundo)
	relogio := time.NewTicker(125 * time.Millisecond)
	defer relogio.Stop()

	for range relogio.C {
		fotoBytes, err := capture.CapturarTelaJPEG(60)
		if err != nil {
			slog.Warn("falha ao capturar quadro", "erro", err)
			continue
		}

		// Envia a foto em formato binário pelo cano aberto
		if err := conn.WriteMessage(websocket.BinaryMessage, fotoBytes); err != nil {
			slog.Info("técnico desconectou", "ip", r.RemoteAddr)
			return
		}
	}
}