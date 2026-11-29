package main

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/DevMiguelOliveira/bip-connect/pkg/capture"
	"github.com/DevMiguelOliveira/bip-connect/pkg/input"
	"github.com/DevMiguelOliveira/bip-connect/pkg/protocol"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	CheckOrigin: func(r *http.Request) bool { return true },
}

const paginaTesteHTML = `<!DOCTYPE html>
<html lang="pt-BR">
<head>
  <meta charset="UTF-8">
  <title>BIP CONNECT — Controle Remoto</title>
  <style>
    body { margin: 0; background: #111; display: flex; justify-content: center; align-items: center; height: 100vh; overflow: hidden; }
    img { max-width: 100%; max-height: 100%; object-fit: contain; cursor: crosshair; user-select: none; }
  </style>
</head>
<body>
  <img id="tela" draggable="false" alt="Aguardando vídeo..." />
  <script>
    const img = document.getElementById("tela");
    const ws = new WebSocket("ws://" + location.host + "/ws");
    ws.binaryType = "blob";

    let urlAnterior = null;
    ws.onmessage = (evento) => {
      const novaUrl = URL.createObjectURL(evento.data);
      img.src = novaUrl;
      if (urlAnterior) URL.revokeObjectURL(urlAnterior);
      urlAnterior = novaUrl;
    };

    // Transforma a posição do clique em porcentagem (0.0 até 1.0) em cima da imagem
    function enviarMouse(tipo, e) {
      if (ws.readyState !== WebSocket.OPEN) return;
      const rect = img.getBoundingClientRect();
      const x = (e.clientX - rect.left) / rect.width;
      const y = (e.clientY - rect.top) / rect.height;
      ws.send(JSON.stringify({ tipo, x, y }));
    }

    // Manda a posição no máximo a cada 30ms para não entupir a rede
    let ultimoEnvio = 0;
    img.addEventListener("mousemove", (e) => {
      const agora = Date.now();
      if (agora - ultimoEnvio > 30) {
        ultimoEnvio = agora;
        enviarMouse("mover", e);
      }
    });

    // Captura clique esquerdo (0) e clique direito (2)
    img.addEventListener("mousedown", (e) => {
      e.preventDefault();
      if (e.button === 0) enviarMouse("clicar_esquerdo", e);
      if (e.button === 2) enviarMouse("clicar_direito", e);
    });

    // Impede abrir o menu do navegador quando você clica com o botão direito
    img.addEventListener("contextmenu", (e) => e.preventDefault());
	
	// Captura qualquer tecla digitada no navegador e manda pro PC remoto
    window.addEventListener("keydown", (e) => {
      if (ws.readyState !== WebSocket.OPEN) return;
      e.preventDefault();
      ws.send(JSON.stringify({ tipo: "tecla", tecla: e.key }));
    });
  </script>
</body>
</html>`

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(paginaTesteHTML))
	})

	http.HandleFunc("/ws", atenderSessao)

	porta := ":8080"
	slog.Info("BIP CONNECT pronto com vídeo + mouse!", "endereco_local", "http://localhost"+porta)

	if err := http.ListenAndServe(porta, nil); err != nil {
		slog.Error("erro ao iniciar servidor", "erro", err)
		os.Exit(1)
	}
}

func atenderSessao(w http.ResponseWriter, r *http.Request) {
	conn, err := upgrader.Upgrade(w, r, nil)
	if err != nil {
		slog.Error("falha ao abrir WebSocket", "erro", err)
		return
	}
	defer conn.Close()

	slog.Info("técnico conectou!", "ip", r.RemoteAddr)

	// Chama o "ajudante" em paralelo (goroutine) só para escutar o mouse
	go escutarMouse(conn)

	// Enquanto isso, o braço principal envia 8 fotos por segundo
	relogio := time.NewTicker(125 * time.Millisecond)
	defer relogio.Stop()

	for range relogio.C {
		fotoBytes, err := capture.CapturarTelaJPEG(60)
		if err != nil {
			continue
		}
		if err := conn.WriteMessage(websocket.BinaryMessage, fotoBytes); err != nil {
			slog.Info("técnico desconectou", "ip", r.RemoteAddr)
			return
		}
	}
}

func escutarMouse(conn *websocket.Conn) {
	for {
		_, mensagem, err := conn.ReadMessage()
		if err != nil {
			return // A ligação caiu, então o ajudante encerra o turno
		}

		var ev protocol.EventoInput
		if err := json.Unmarshal(mensagem, &ev); err != nil {
			continue
		}

		switch ev.Tipo {
		case "mover":
			input.MoverMouse(ev.X, ev.Y)
		case "clicar_esquerdo":
			input.MoverMouse(ev.X, ev.Y)
			input.ClicarEsquerdo()
		case "clicar_direito":
			input.MoverMouse(ev.X, ev.Y)
			input.ClicarDireito()
		case "tecla":
			input.DigitarTecla(ev.Tecla)
		}
	}
}