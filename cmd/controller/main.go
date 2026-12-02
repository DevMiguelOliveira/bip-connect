package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"strings"
)

const controllerHTML = `<!DOCTYPE html>
<html lang="pt-BR">
<head>
  <meta charset="UTF-8">
  <title>BIP CONNECT — Controller</title>
  <style>
    * { box-sizing: border-box; font-family: system-ui, sans-serif; }
    body { margin: 0; background: #0f172a; color: #f8fafc; display: flex; flex-direction: column; height: 100vh; overflow: hidden; }
    header { display: flex; flex-wrap: wrap; gap: 10px; align-items: center; padding: 10px 16px; background: #1e293b; border-bottom: 1px solid #334155; font-size: 13px; }
    input[type="text"], input[type="password"] { padding: 6px 10px; border-radius: 6px; border: 1px solid #475569; background: #0f172a; color: #fff; }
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
    <label>Host ID: <input type="text" id="hostId" value="loja-01" size="10" /></label>
    <label>Signaling: <input type="text" id="signalingUrl" value="wss://bip-connect-signal.bipconnect.workers.dev/ws" size="42" /></label>
    <label>Token: <input type="password" id="authToken" placeholder="SIGNAL_CONTROLLER_AUTH_TOKEN" size="16" /></label>
    <label><input type="checkbox" id="forceRelay" /> Forçar TURN</label>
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
    const tokenInput = document.getElementById("authToken");
    const forceRelayInput = document.getElementById("forceRelay");
    const btnConnect = document.getElementById("btnConnect");

    let ws = null;
    let pc = null;
    let dcInput = null;
    let previousObjectUrl = null;

    function setStatus(text, color) {
      statusEl.textContent = text;
      statusEl.style.background = color;
    }

    function deriveIceEndpoint(wsUrl) {
      return wsUrl
        .replace(/^wss:\/\//, "https://")
        .replace(/^ws:\/\//, "http://")
        .replace(/\/ws$/, "") + "/ice-servers";
    }

    function deriveWebSocketTicketEndpoint(wsUrl) {
      return wsUrl
        .replace(/^wss:\/\//, "https://")
        .replace(/^ws:\/\//, "http://")
        .replace(/\/ws$/, "") + "/ws-tickets";
    }

    async function createWebSocketTicket(wsUrl, token, controllerId, targetHost) {
      const endpoint = deriveWebSocketTicketEndpoint(wsUrl);
      const resp = await fetch(endpoint, {
        method: "POST",
        headers: {
          Authorization: "Bearer " + token,
          "Content-Type": "application/json"
        },
        body: JSON.stringify({ controllerId, hostId: targetHost })
      });
      if (!resp.ok) {
        throw new Error("HTTP " + resp.status + " ao solicitar ticket WebSocket");
      }
      const data = await resp.json();
      if (!data.ticket) {
        throw new Error("Resposta sem ticket WebSocket");
      }
      return data.ticket;
    }

    // Obtém credenciais TURN efêmeras no Worker antes de abrir a PeerConnection.
    async function loadIceServers(wsUrl, token) {
      const endpoint = deriveIceEndpoint(wsUrl);
      const headers = token ? { Authorization: "Bearer " + token } : {};
      const resp = await fetch(endpoint, { headers });
      if (!resp.ok) {
        throw new Error("HTTP " + resp.status + " ao obter servidores ICE");
      }
      const data = await resp.json();
      return data.iceServers || [];
    }

    // Consulta RTCPeerConnection.getStats() para identificar o tipo de rota ICE ativa.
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
      const wsUrl = signalingInput.value.trim();
      const token = tokenInput.value.trim();
      const controllerId = "ctrl-" + Math.floor(Math.random() * 9000 + 1000);
      const pendingIce = [];

      let iceServers;
      try {
        setStatus("Obtendo credenciais ICE/TURN...", "#b45309");
        iceServers = await loadIceServers(wsUrl, token);
      } catch (err) {
        setStatus("Falha ICE: " + err.message, "#b91c1c");
        return;
      }

      let ticket;
      try {
        setStatus("Solicitando ticket WebSocket...", "#b45309");
        ticket = await createWebSocketTicket(wsUrl, token, controllerId, targetHost);
      } catch (err) {
        setStatus("Falha ticket: " + err.message, "#b91c1c");
        return;
      }

      setStatus("Conectando à sinalização...", "#b45309");
      const ticketQuery = new URLSearchParams({
        id: controllerId,
        role: "controller",
        host_id: targetHost,
        ticket
      });
      ws = new WebSocket(wsUrl + "?" + ticketQuery.toString());

      ws.onerror = () => setStatus("Erro na sinalização", "#b91c1c");

      ws.onopen = async () => {
        setStatus("Negociando ICE/DTLS...", "#b45309");

        // Quando forceRelay está ativo, restringe a negociação a candidatos TURN para validar o fallback.
        const rtcConfig = {
          iceServers,
          iceTransportPolicy: forceRelayInput.checked ? "relay" : "all"
        };

        pc = new RTCPeerConnection(rtcConfig);

        const dcScreen = pc.createDataChannel("tela");
        dcScreen.binaryType = "arraybuffer";
        dcScreen.onmessage = (ev) => {
          const blob = new Blob([ev.data], { type: "image/jpeg" });
          const nextUrl = URL.createObjectURL(blob);
          img.src = nextUrl;
          if (previousObjectUrl) URL.revokeObjectURL(previousObjectUrl);
          previousObjectUrl = nextUrl;
        };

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

	addr := flag.String("addr", "127.0.0.1:8082", "Endereço e porta HTTP local da interface do controller")
	flag.Parse()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = w.Write([]byte(controllerHTML))
	})

	url := "http://" + *addr
	if strings.HasPrefix(*addr, ":") {
		url = "http://localhost" + *addr
	}
	slog.Info("interface do controller disponível", "url", url)
	if err := http.ListenAndServe(*addr, nil); err != nil {
		slog.Error("falha ao iniciar servidor HTTP do controller", "erro", err)
		os.Exit(1)
	}
}
