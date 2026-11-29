package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
)

const controllerHTML = `<!DOCTYPE html>
<html lang="pt-BR">
<head>
  <meta charset="UTF-8">
  <title>BIP CONNECT — Controller</title>
  <style>
    * { box-sizing: border-box; font-family: system-ui, sans-serif; }
    body { margin: 0; background: #0f172a; color: #f8fafc; display: flex; flex-direction: column; height: 100vh; overflow: hidden; }
    header { display: flex; gap: 10px; align-items: center; padding: 10px 16px; background: #1e293b; border-bottom: 1px solid #334155; }
    input { padding: 6px 10px; border-radius: 6px; border: 1px solid #475569; background: #0f172a; color: #fff; }
    button { padding: 7px 14px; border-radius: 6px; border: none; background: #2563eb; color: #fff; font-weight: 600; cursor: pointer; }
    button:hover { background: #1d4ed8; }
    #status { margin-left: auto; font-size: 13px; padding: 4px 10px; border-radius: 999px; background: #334155; }
    main { flex: 1; display: flex; justify-content: center; align-items: center; overflow: hidden; background: #020617; }
    img { max-width: 100%; max-height: 100%; object-fit: contain; cursor: crosshair; user-select: none; }
  </style>
</head>
<body>
  <header>
    <strong>BIP CONNECT</strong>
    <label>Host ID: <input id="hostId" value="loja-01" size="12" /></label>
    <label>Signaling: <input id="signalingUrl" value="wss://bip-connect-signal.bipconnect.workers.dev/ws" size="46" /></label>
    <button id="btnConnect">Conectar</button>
    <span id="status">Desconectado</span>
  </header>
  <main>
    <img id="screen" draggable="false" alt="Aguardando conexão com o host remoto" />
  </main>

  <script>
    const img = document.getElementById("screen");
    const statusEl = document.getElementById("status");
    const hostInput = document.getElementById("hostId");
    const signalingInput = document.getElementById("signalingUrl");
    const btnConnect = document.getElementById("btnConnect");

    let ws = null;
    let pc = null;
    let dcInput = null;
    let previousObjectUrl = null;

    function setStatus(text, color) {
      statusEl.textContent = text;
      statusEl.style.background = color;
    }

    // Consulta a API RTCPeerConnection.getStats() para identificar o tipo de rota ICE ativa.
    async function reportSelectedRoute(peerConn) {
      try {
        const stats = await peerConn.getStats();
        let selectedPair = null;

        stats.forEach((report) => {
          if (report.type === "transport" && report.selectedCandidatePairId) {
            selectedPair = stats.get(report.selectedCandidatePairId);
          }
        });

        if (!selectedPair) {
          stats.forEach((report) => {
            if (report.type === "candidate-pair" && report.state === "succeeded" && report.nominated) {
              selectedPair = report;
            }
          });
        }

        if (selectedPair) {
          const local = stats.get(selectedPair.localCandidateId);
          const remote = stats.get(selectedPair.remoteCandidateId);
          if (local && remote) {
            setStatus("Conectado E2EE (" + local.candidateType + " -> " + remote.candidateType + ")", "#15803d");
          }
        }
      } catch {}
    }

    btnConnect.addEventListener("click", startSession);

    async function startSession() {
      if (pc) pc.close();
      if (ws) ws.close();

      const targetHost = hostInput.value.trim();
      const controllerId = "ctrl-" + Math.floor(Math.random() * 9000 + 1000);
      const pendingIce = [];

      setStatus("Conectando à sinalização...", "#b45309");
      ws = new WebSocket(signalingInput.value.trim() + "?id=" + controllerId);

      ws.onerror = () => setStatus("Erro na sinalização", "#b91c1c");

      ws.onopen = async () => {
        setStatus("Negociando ICE/DTLS...", "#b45309");

        pc = new RTCPeerConnection({
          iceServers: [
            { urls: ["stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"] }
          ]
        });

        // Canal dedicado à recepção de frames JPEG enviados pelo host.
        const dcScreen = pc.createDataChannel("tela");
        dcScreen.binaryType = "arraybuffer";
        dcScreen.onmessage = (ev) => {
          const blob = new Blob([ev.data], { type: "image/jpeg" });
          const nextUrl = URL.createObjectURL(blob);
          img.src = nextUrl;
          if (previousObjectUrl) URL.revokeObjectURL(previousObjectUrl);
          previousObjectUrl = nextUrl;
        };

        // Canal dedicado ao envio de eventos de mouse e teclado.
        dcInput = pc.createDataChannel("input");

        pc.onconnectionstatechange = () => {
          const state = pc.connectionState;
          if (state === "connected") {
            setStatus("Conectado (WebRTC E2EE)", "#15803d");
            reportSelectedRoute(pc);
          } else if (state === "failed" || state === "disconnected") {
            setStatus("Conexão falhou/encerrada (" + state + ")", "#b91c1c");
          }
        };

        pc.onicecandidate = (ev) => {
          if (ev.candidate && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({
              de: controllerId,
              para: targetHost,
              tipo: "ice",
              dados: ev.candidate.toJSON()
            }));
          }
        };

        const offer = await pc.createOffer();
        await pc.setLocalDescription(offer);
        ws.send(JSON.stringify({
          de: controllerId,
          para: targetHost,
          tipo: "offer",
          dados: offer
        }));
      };

      ws.onmessage = async (ev) => {
        const msg = JSON.parse(ev.data);
        if (msg.tipo === "answer") {
          await pc.setRemoteDescription(msg.dados);
          // Processa candidatos ICE recebidos antes da aplicação da RemoteDescription.
          while (pendingIce.length > 0) {
            await pc.addIceCandidate(pendingIce.shift());
          }
        } else if (msg.tipo === "ice") {
          if (pc.remoteDescription) {
            await pc.addIceCandidate(msg.dados);
          } else {
            pendingIce.push(msg.dados);
          }
        }
      };
    }

    function sendInput(payload) {
      if (dcInput && dcInput.readyState === "open") {
        dcInput.send(JSON.stringify(payload));
      }
    }

    function sendMouse(type, e) {
      const rect = img.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) return;
      const x = (e.clientX - rect.left) / rect.width;
      const y = (e.clientY - rect.top) / rect.height;
      sendInput({ tipo: type, x, y });
    }

    // Limita eventos de mousemove a ~33 Hz para evitar saturação do DataChannel.
    let lastMoveTs = 0;
    img.addEventListener("mousemove", (e) => {
      const now = Date.now();
      if (now - lastMoveTs > 30) {
        lastMoveTs = now;
        sendMouse("mover", e);
      }
    });

    img.addEventListener("mousedown", (e) => {
      e.preventDefault();
      if (document.activeElement) document.activeElement.blur();
      if (e.button === 0) sendMouse("clicar_esquerdo", e);
      if (e.button === 2) sendMouse("clicar_direito", e);
    });

    img.addEventListener("contextmenu", (e) => e.preventDefault());

    window.addEventListener("keydown", (e) => {
      if (document.activeElement && document.activeElement.tagName === "INPUT") return;
      if (!dcInput || dcInput.readyState !== "open") return;
      e.preventDefault();
      sendInput({ tipo: "tecla", tecla: e.key });
    });
  </script>
</body>
</html>`

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	addr := flag.String("addr", ":8082", "Endereço e porta HTTP local da interface do controller")
	flag.Parse()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(controllerHTML))
	})

	slog.Info("interface do controller disponível", "url", "http://localhost"+*addr)
	if err := http.ListenAndServe(*addr, nil); err != nil {
		slog.Error("falha ao iniciar servidor HTTP do controller", "erro", err)
		os.Exit(1)
	}
}