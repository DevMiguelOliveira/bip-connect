package main

import (
	"log/slog"
	"net/http"
	"os"
)

const paginaTecnicoHTML = `<!DOCTYPE html>
<html lang="pt-BR">
<head>
  <meta charset="UTF-8">
  <title>BIP CONNECT — Técnico (WebRTC)</title>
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
    <label>Loja: <input id="idLoja" value="loja-01" size="12" /></label>
    <label>Cupido: <input id="urlCupido" size="28" /></label>
    <button id="btnConectar">Conectar</button>
    <span id="status">Desconectado</span>
  </header>
  <main>
    <img id="tela" draggable="false" alt="Clique em Conectar para acessar a loja" />
  </main>

  <script>
    const img = document.getElementById("tela");
    const statusEl = document.getElementById("status");
    const inputLoja = document.getElementById("idLoja");
    const inputCupido = document.getElementById("urlCupido");
    const btnConectar = document.getElementById("btnConectar");

    // Preenche automaticamente o endereço do Cupido usando o mesmo IP desta página
    inputCupido.value = "ws://" + location.hostname + ":8081/ws";

    let ws = null;
    let pc = null;
    let dcInput = null;
    let urlAnterior = null;

    function mudarStatus(texto, cor) {
      statusEl.textContent = texto;
      statusEl.style.background = cor;
    }

    btnConectar.addEventListener("click", iniciarConexao);

    async function iniciarConexao() {
      if (pc) pc.close();
      if (ws) ws.close();

      const idLoja = inputLoja.value.trim();
      const idTecnico = "tecnico-" + Math.floor(Math.random() * 9000 + 1000);
      const filaIce = []; // Guarda candidatos ICE se chegarem antes da resposta (answer)

      mudarStatus("Chamando o Cupido...", "#b45309");
      ws = new WebSocket(inputCupido.value.trim() + "?id=" + idTecnico);

      ws.onerror = () => mudarStatus("Erro ao falar com o Cupido", "#b91c1c");

      ws.onopen = async () => {
        mudarStatus("Negociando túnel seguro...", "#b45309");

        // 1. Cria o motor WebRTC usando os mesmos espelhos STUN gratuitos
        pc = new RTCPeerConnection({
          iceServers: [
            { urls: ["stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"] }
          ]
        });

        // 2. Cria os dois canais separados dentro do túnel: "tela" e "input"
        const dcTela = pc.createDataChannel("tela");
        dcTela.binaryType = "arraybuffer";
        dcTela.onmessage = (ev) => {
          const blob = new Blob([ev.data], { type: "image/jpeg" });
          const novaUrl = URL.createObjectURL(blob);
          img.src = novaUrl;
          if (urlAnterior) URL.revokeObjectURL(urlAnterior);
          urlAnterior = novaUrl;
        };

        dcInput = pc.createDataChannel("input");

        // 3. Acompanha o estado da conexão criptografada
        pc.onconnectionstatechange = () => {
          const st = pc.connectionState;
          if (st === "connected") {
            mudarStatus("Conectado (WebRTC E2EE)", "#15803d");
          } else if (st === "failed" || st === "disconnected") {
            mudarStatus("Conexão encerrada (" + st + ")", "#b91c1c");
          }
        };

        // 4. Sempre que descobrir um endereço de rede (ICE), manda para a loja via Cupido
        pc.onicecandidate = (ev) => {
          if (ev.candidate && ws.readyState === WebSocket.OPEN) {
            ws.send(JSON.stringify({
              de: idTecnico,
              para: idLoja,
              tipo: "ice",
              dados: ev.candidate.toJSON()
            }));
          }
        };

        // 5. Escreve a carta de apresentação (Offer) e manda para a loja
        const oferta = await pc.createOffer();
        await pc.setLocalDescription(oferta);
        ws.send(JSON.stringify({
          de: idTecnico,
          para: idLoja,
          tipo: "offer",
          dados: oferta
        }));
      };

      // Recebe a resposta ("answer") e os endereços ("ice") enviados pela loja
      ws.onmessage = async (ev) => {
        const msg = JSON.parse(ev.data);
        if (msg.tipo === "answer") {
          await pc.setRemoteDescription(msg.dados);
          // Processa qualquer candidato ICE que tenha chegado adiantado
          while (filaIce.length > 0) {
            await pc.addIceCandidate(filaIce.shift());
          }
        } else if (msg.tipo === "ice") {
          if (pc.remoteDescription) {
            await pc.addIceCandidate(msg.dados);
          } else {
            filaIce.push(msg.dados);
          }
        }
      };
    }

    // Envia mouse e teclado pelo canal dedicado "input"
    function enviarInput(obj) {
      if (dcInput && dcInput.readyState === "open") {
        dcInput.send(JSON.stringify(obj));
      }
    }

    function enviarMouse(tipo, e) {
      const rect = img.getBoundingClientRect();
      if (rect.width === 0 || rect.height === 0) return;
      const x = (e.clientX - rect.left) / rect.width;
      const y = (e.clientY - rect.top) / rect.height;
      enviarInput({ tipo, x, y });
    }

    let ultimoEnvio = 0;
    img.addEventListener("mousemove", (e) => {
      const agora = Date.now();
      if (agora - ultimoEnvio > 30) {
        ultimoEnvio = agora;
        enviarMouse("mover", e);
      }
    });

    img.addEventListener("mousedown", (e) => {
      e.preventDefault();
      // Tira o foco das caixinhas de texto para o teclado ir direto pra loja
      if (document.activeElement) document.activeElement.blur();
      if (e.button === 0) enviarMouse("clicar_esquerdo", e);
      if (e.button === 2) enviarMouse("clicar_direito", e);
    });

    img.addEventListener("contextmenu", (e) => e.preventDefault());

    window.addEventListener("keydown", (e) => {
      // Se o técnico estiver digitando o nome da loja lá em cima, não manda pra loja!
      if (document.activeElement && document.activeElement.tagName === "INPUT") return;
      if (!dcInput || dcInput.readyState !== "open") return;
      e.preventDefault();
      enviarInput({ tipo: "tecla", tecla: e.key });
    });
  </script>
</body>
</html>`

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write([]byte(paginaTecnicoHTML))
	})

	porta := ":8082"
	slog.Info("App do Técnico (Controller) pronto!",
		"endereco_local", "http://localhost"+porta,
	)

	if err := http.ListenAndServe(porta, nil); err != nil {
		slog.Error("erro ao iniciar controller", "erro", err)
		os.Exit(1)
	}
}