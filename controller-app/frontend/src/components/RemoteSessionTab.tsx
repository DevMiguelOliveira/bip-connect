import { useCallback, useEffect, useRef, useState } from "react";
import { AdminService } from "../../bindings/github.com/DevMiguelOliveira/bip-connect/controller-app";

interface RemoteSessionTabProps {
  hostId: string;
  hostname: string;
  isActive: boolean;
  onClose: () => void;
  permissoes: string[];
}

type SessionStatus = "connecting" | "connected" | "failed" | "disconnected";

interface PressedKey {
  key: string;
  ctrl: boolean;
  alt: boolean;
  meta: boolean;
}

interface PressedPointerButton {
  button: string;
  x: number;
  y: number;
}

const TURN_CREDENTIAL_REFRESH_AFTER_MS = 18 * 60 * 60 * 1000;

interface SessionMetrics {
  latency: number | null;
  fps: number | null;
  quality: "excelente" | "boa" | "regular" | "ruim" | null;
  route: string | null;
  bytesReceived: number | null;
}

export default function RemoteSessionTab({
  hostId,
  hostname,
  isActive,
  onClose,
  permissoes,
}: RemoteSessionTabProps) {
  const imgRef = useRef<HTMLImageElement | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const pcRef = useRef<RTCPeerConnection | null>(null);
  const dcInputRef = useRef<RTCDataChannel | null>(null);
  const dcChatRef = useRef<RTCDataChannel | null>(null);
  const dcArquivosRef = useRef<RTCDataChannel | null>(null);
  const relayActiveRef = useRef(false);
  const lastObjectUrlRef = useRef<string | null>(null);
  const lastMouseSentRef = useRef<number>(0);
  const pressedKeysRef = useRef(new Map<string, PressedKey>());
  const pressedButtonsRef = useRef(new Map<number, PressedPointerButton>());
  const gravacaoCanvasRef = useRef<HTMLCanvasElement | null>(null);
  const gravacaoCtxRef = useRef<CanvasRenderingContext2D | null>(null);
  const gravacaoDesenhandoRef = useRef(false);
  const mediaRecorderRef = useRef<MediaRecorder | null>(null);
  const recordedChunksRef = useRef<Blob[]>([]);
  const gravacaoIntervalRef = useRef<number | null>(null);
  const gravacaoInicioRef = useRef<number>(0);

  const [status, setStatus] = useState<SessionStatus>("connecting");
  const [statusText, setStatusText] = useState("Iniciando sinalização...");
  const [hasFrame, setHasFrame] = useState(false);
  const [routeLabel, setRouteLabel] = useState("—");
  const [forceRelay, setForceRelay] = useState(false);
  const [reconnectSeq, setReconnectSeq] = useState(0);
  const [metrics, setMetrics] = useState<SessionMetrics>({
    latency: null,
    fps: null,
    quality: null,
    route: null,
    bytesReceived: null,
  });
  const [displays, setDisplays] = useState<{ id: number; name: string; active: boolean }[]>([]);
	const [arquivosHost, setArquivosHost] = useState<{ id: string; nome: string; tamanho: number; status: string }[]>([]);
	const [transferencias, setTransferencias] = useState<{ id: string; nome: string; tipo: "download" | "upload"; status: string; percentual: number; velocidade: string }[]>([]);
	const [arquivoSelecionado, setArquivoSelecionado] = useState<string | null>(null);
	const [arquivoParaUpload, setArquivoParaUpload] = useState<File | null>(null);
	const [abrirPainelArquivos, setAbrirPainelArquivos] = useState(false);
	const [mensagensChat, setMensagensChat] = useState<{ id: string; texto: string; origem: "local" | "remoto"; timestamp: number }[]>([]);
	const [textoChat, setTextoChat] = useState("");
	const [abrirPainelChat, setAbrirPainelChat] = useState(false);
  const [selectedDisplayId, setSelectedDisplayId] = useState<number | null>(null);
  const [fullscreen, setFullscreen] = useState(false);
  const [compact, setCompact] = useState(false);
  const [gravando, setGravando] = useState(false);
  const [tempoGravacao, setTempoGravacao] = useState(0);

  // Verifica se o usuário logado possui a permissão necessária.
  const temPermissao = (necessaria: string) => permissoes.includes(necessaria);
  const lastFrameTimeRef = useRef<number>(0);
  const frameCountRef = useRef(0);
  const metricsTimerRef = useRef<number | null>(null);

  const releaseInputs = useCallback(() => {
    const dc = dcInputRef.current;
    if (dc?.readyState === "open") {
      for (const pressed of pressedKeysRef.current.values()) {
        dc.send(JSON.stringify({
          tipo: "key_up",
          tecla: pressed.key,
          ctrl: pressed.ctrl,
          alt: pressed.alt,
          meta: pressed.meta,
        }));
      }
      for (const pressed of pressedButtonsRef.current.values()) {
        dc.send(JSON.stringify({
          tipo: "mouse_up",
          botao: pressed.button,
          x: pressed.x,
          y: pressed.y,
        }));
      }
    }
    pressedKeysRef.current.clear();
    pressedButtonsRef.current.clear();
  }, []);

  const cleanup = useCallback(() => {
    releaseInputs();
    if (metricsTimerRef.current !== null) {
      window.clearInterval(metricsTimerRef.current);
      metricsTimerRef.current = null;
    }
    if (gravacaoIntervalRef.current !== null) {
      window.cancelAnimationFrame(gravacaoIntervalRef.current);
      gravacaoIntervalRef.current = null;
    }
    gravacaoDesenhandoRef.current = false;
    if (mediaRecorderRef.current && mediaRecorderRef.current.state !== "inactive") {
      mediaRecorderRef.current.stop();
    }
    mediaRecorderRef.current = null;
    gravacaoCanvasRef.current = null;
    gravacaoCtxRef.current = null;
    if (dcInputRef.current) {
      dcInputRef.current.close();
      dcInputRef.current = null;
    }
    if (pcRef.current) {
      pcRef.current.close();
      pcRef.current = null;
    }
    if (wsRef.current) {
      wsRef.current.close();
      wsRef.current = null;
    }
    if (lastObjectUrlRef.current) {
      URL.revokeObjectURL(lastObjectUrlRef.current);
      lastObjectUrlRef.current = null;
    }
  }, [releaseInputs]);

  const sendInput = useCallback((payload: Record<string, unknown>) => {
    const dc = dcInputRef.current;
    if (dc && dc.readyState === "open") {
      dc.send(JSON.stringify(payload));
    }
  }, []);

  // Estabelece a sessão WebRTC E2EE (Sinalização + ICE/TURN + DataChannels)
  useEffect(() => {
    let cancelled = false;
    let credentialRefreshTimer: number | null = null;
    let credentialRefreshTriggered = false;
    cleanup();
    relayActiveRef.current = false;
    setHasFrame(false);
    setStatus("connecting");
    setStatusText("Obtendo credenciais ICE/TURN...");
    setRouteLabel("—");

    const controllerId = `admin-${Math.floor(Math.random() * 9000 + 1000)}`;
    const pendingIce: RTCIceCandidateInit[] = [];

    const scheduleTurnCredentialRefresh = (pc: RTCPeerConnection, ws: WebSocket) => {
      if (
        credentialRefreshTriggered ||
        credentialRefreshTimer !== null ||
        (!forceRelay && !relayActiveRef.current)
      ) {
        return;
      }

      credentialRefreshTimer = window.setTimeout(() => {
        credentialRefreshTimer = null;
        if (
          cancelled ||
          pcRef.current !== pc ||
          wsRef.current !== ws ||
          pc.connectionState !== "connected" ||
          ws.readyState !== WebSocket.OPEN
        ) {
          return;
        }

        credentialRefreshTriggered = true;
        setStatusText("Renovando credenciais TURN...");
        setReconnectSeq((n) => n + 1);
      }, TURN_CREDENTIAL_REFRESH_AFTER_MS);
    };

    (async () => {
      try {
        if (!temPermissao("visual")) {
          setStatus("failed");
          setStatusText("Sem permissão para visualizar esta tela.");
          return;
        }

        const [wsUrl, iceServers] = await Promise.all([
          AdminService.GetSignalingURL(controllerId, hostId),
          AdminService.GetICEServers(),
        ]);

        if (cancelled) return;

        const hasTurnServer = (iceServers ?? []).some((server) =>
          (server.urls ?? []).some((url) => /^turns?:/i.test(url))
        );
        if (forceRelay && !hasTurnServer) {
          setStatus("failed");
          setStatusText("TURN indisponível: configure TURN_KEY_ID e TURN_KEY_API_TOKEN no Worker.");
          return;
        }

        setStatusText("Conectando à sinalização...");
        const ws = new WebSocket(wsUrl);
        wsRef.current = ws;

        ws.onerror = () => {
          if (!cancelled) {
            if (pcRef.current?.connectionState === "connected") {
              setStatusText("Sessão ativa; houve uma falha na sinalização.");
            } else {
              setStatus("failed");
              setStatusText("Falha na sinalização WebSocket");
            }
          }
        };

        ws.onclose = () => {
          if (!cancelled) {
            if (pcRef.current?.connectionState === "connected") {
              setStatus("connected");
              setStatusText("Sessão ativa; sinalização encerrada.");
            } else {
              setStatus("disconnected");
              setStatusText("Sinalização encerrada. Reconecte para continuar.");
            }
          }
        };

        ws.onopen = async () => {
          if (cancelled) return;
          setStatusText("Negociando túnel WebRTC E2EE...");

          const pc = new RTCPeerConnection({
            iceServers: (iceServers ?? []) as RTCIceServer[],
            iceTransportPolicy: forceRelay ? "relay" : "all",
          });
          pcRef.current = pc;

          // Canal de vídeo/frames vindo do Bip Connect Host
          const dcTela = pc.createDataChannel("tela");
          dcTela.binaryType = "arraybuffer";
          dcTela.onmessage = (ev) => {
            if (!imgRef.current) return;
            const blob = new Blob([ev.data], { type: "image/jpeg" });
            const nextUrl = URL.createObjectURL(blob);
            imgRef.current.src = nextUrl;
            if (lastObjectUrlRef.current) {
              URL.revokeObjectURL(lastObjectUrlRef.current);
            }
            lastObjectUrlRef.current = nextUrl;
            setHasFrame(true);

            // Contagem de FPS
            const now = Date.now();
            frameCountRef.current++;
            if (now - lastFrameTimeRef.current >= 1000) {
              setMetrics((prev) => ({ ...prev, fps: frameCountRef.current }));
              frameCountRef.current = 0;
              lastFrameTimeRef.current = now;
            }
          };

          // Canal dedicado de mouse, teclado e scroll.
          dcInputRef.current = pc.createDataChannel("input");

          // Canal dedicado de transferencia de arquivos.
          dcArquivosRef.current = pc.createDataChannel("arquivos");
          dcArquivosRef.current.binaryType = "arraybuffer";
          dcArquivosRef.current.onopen = () => {
            setStatusText((prev) => prev + " | Canal de arquivos pronto");
          };

          // Canal dedicado de chat de texto.
          dcChatRef.current = pc.createDataChannel("chat");
          dcChatRef.current.onopen = () => {
            setStatusText((prev) => prev + " | Canal de chat pronto");
          };
          dcChatRef.current.onmessage = (ev) => {
            try {
              const msg = JSON.parse(ev.data);
              if (msg.tipo === "chat_mensagem") {
                setMensagensChat((prev) => [...prev, {
                  id: msg.id || Date.now().toString(),
                  texto: msg.texto,
                  origem: "remoto",
                  timestamp: msg.timestamp || Date.now(),
                }]);
              }
            } catch {
              // falha silenciosa ao processar mensagem de chat
            }
          };
          dcArquivosRef.current.onmessage = (ev) => {
            try {
              const texto = new TextDecoder().decode(ev.data);
              const msg = JSON.parse(texto);
              if (msg.tipo === "arquivo_lista_response") {
                const arquivos: { id: string; nome: string; tamanho: number; status: string }[] = (msg.arquivos ?? []).map((a: any) => ({
                  id: a.id,
                  nome: a.nome,
                  tamanho: a.tamanho,
                  status: a.status,
                }));
                setArquivosHost(arquivos);
              } else if (msg.tipo === "arquivo_download_response") {
                const chunk = msg as any;
                const t = transferencias.find((t) => t.id === chunk.arquivo_id);
                if (!t) return;
                const dadosUint8 = new Uint8Array(chunk.dados ?? []);
                // Simula gravacao local (em producao real, usaria File System Access API)
                const novoPercentual = chunk.concluido ? 100 : Math.min(100, t.percentual + (dadosUint8.length / (t.nome.length + 1)) * 100);
                setTransferencias((prev) => prev.map((tt) => tt.id === chunk.arquivo_id ? { ...tt, percentual: novoPercentual, status: chunk.concluido ? "concluido" : "transferindo" } : tt));
                if (chunk.concluido) {
                  setStatusText(`Download concluido: ${t.nome}`);
                }
              } else if (msg.tipo === "arquivo_upload_aceite") {
                const aceito = msg as any;
                const t = transferencias.find((tt) => tt.id === aceito.arquivo_id);
                if (t && aceito.aceito) {
                  setTransferencias((prev) => prev.map((tt) => tt.id === aceito.arquivo_id ? { ...tt, status: "transferindo", percentual: 0 } : tt));
                  iniciarUploadChunks(aceito.arquivo_id, arquivoParaUpload!);
                } else {
                  setStatusText("Upload recusado pelo host");
                  setTransferencias((prev) => prev.filter((tt) => tt.id !== aceito.arquivo_id));
                }
              } else if (msg.tipo === "arquivo_upload_concluido") {
                const concl = msg as any;
                setTransferencias((prev) => prev.map((tt) => tt.id === concl.arquivo_id ? { ...tt, status: concl.sucesso ? "concluido" : "erro", percentual: concl.sucesso ? 100 : tt.percentual } : tt));
                if (concl.sucesso) {
                  setStatusText("Upload concluido com sucesso");
                  setArquivoParaUpload(null);
                } else {
                  setStatusText(`Erro no upload: ${concl.mensagem || "desconhecido"}`);
                }
              } else if (msg.tipo === "monitor_lista_response") {
                const resp = msg as any;
                const monitores = (resp.monitores ?? []).map((m: any) => ({
                  id: m.id,
                  name: m.name,
                  active: m.ativo,
                }));
                setDisplays(monitores);
                if (monitores.length > 0 && selectedDisplayId === null) {
                  const primario = monitores.find((m) => m.active);
                  if (primario) setSelectedDisplayId(primario.id);
                }
              } else if (msg.tipo === "monitor_trocar_response") {
                const resp = msg as any;
                if (resp.sucesso) {
                  setStatusText(`Monitor alterado para ${resp.monitor_id}`);
                } else {
                  setStatusText(`Erro ao trocar monitor: ${resp.mensagem || "desconhecido"}`);
                }
              }
            } catch {
              // falha silenciosa ao processar mensagem de arquivo
            }
          };

          pc.onconnectionstatechange = async () => {
            if (cancelled) return;
            const st = pc.connectionState;
            if (st === "connected") {
              setStatus("connected");
              setStatusText("Conectado (WebRTC E2EE)");

              try {
                const stats = await pc.getStats();
                if (cancelled || pcRef.current !== pc) return;

                const transport = Array.from(stats.values()).find(
                  (report): report is RTCTransportStats => report.type === "transport"
                );
                let selectedPair: RTCIceCandidatePairStats | undefined;
                if (transport?.selectedCandidatePairId) {
                  const pair = stats.get(transport.selectedCandidatePairId);
                  if (pair?.type === "candidate-pair") {
                    selectedPair = pair;
                  }
                }
                if (!selectedPair) {
                  selectedPair = Array.from(stats.values()).find(
                    (report): report is RTCIceCandidatePairStats =>
                      report.type === "candidate-pair" &&
                      report.state === "succeeded" &&
                      report.nominated === true
                  );
                }

                if (selectedPair) {
                  const local = stats.get(selectedPair.localCandidateId);
                  const remote = stats.get(selectedPair.remoteCandidateId);
                  if (local?.type === "local-candidate" && remote?.type === "remote-candidate") {
                    relayActiveRef.current =
                      local.candidateType === "relay" || remote.candidateType === "relay";
                    setRouteLabel(`${local.candidateType} → ${remote.candidateType}`);
                  }
                }

                startMetricsCollection(pc);
              } catch {
                setStatusText(
                  forceRelay
                    ? "Conectado via TURN; falha ao consultar a rota ICE."
                    : "Conectado, mas não foi possível identificar a rota ICE."
                );
              }

              scheduleTurnCredentialRefresh(pc, ws);
            } else if (st === "failed" || st === "disconnected" || st === "closed") {
              setStatus(st === "failed" ? "failed" : "disconnected");
              setStatusText(`Conexão encerrada (${st})`);
            }
          };

          pc.onicecandidate = (ev) => {
            if (ev.candidate && ws.readyState === WebSocket.OPEN) {
              ws.send(
                JSON.stringify({
                  de: controllerId,
                  para: hostId,
                  tipo: "ice",
                  dados: ev.candidate.toJSON(),
                })
              );
            }
          };

          const offer = await pc.createOffer();
          await pc.setLocalDescription(offer);
          ws.send(
            JSON.stringify({
              de: controllerId,
              para: hostId,
              tipo: "offer",
              dados: offer,
            })
          );
        };

        ws.onmessage = async (ev) => {
          const pc = pcRef.current;
          if (!pc) return;
          const msg = JSON.parse(ev.data);

          if (msg.tipo === "error") {
            const code = typeof msg.dados?.code === "string" ? msg.dados.code : "";
            setStatus("failed");
            setStatusText(
              code === "peer_offline"
                ? "Host offline: confirme que o agente está conectado."
                : "A sinalização recusou a conexão. Tente reconectar."
            );
          } else if (msg.tipo === "answer") {
            await pc.setRemoteDescription(msg.dados);
            while (pendingIce.length > 0) {
              const cand = pendingIce.shift();
              if (cand) await pc.addIceCandidate(cand);
            }
          } else if (msg.tipo === "ice") {
            if (pc.remoteDescription) {
              await pc.addIceCandidate(msg.dados);
            } else {
              pendingIce.push(msg.dados);
            }
          }
        };
      } catch (err) {
        if (!cancelled) {
          setStatus("failed");
          setStatusText(err instanceof Error ? err.message : String(err));
        }
      }
    })();

    return () => {
      cancelled = true;
      if (credentialRefreshTimer !== null) {
        window.clearTimeout(credentialRefreshTimer);
      }
      cleanup();
    };
  }, [hostId, forceRelay, reconnectSeq, cleanup]);

  // Captura teclado apenas quando esta aba de sessão está em foco.
  useEffect(() => {
    if (!isActive) return;

    const isLocalControl = (target: EventTarget | null) =>
      target instanceof HTMLElement &&
      (target.isContentEditable ||
        target.closest("input, textarea, select, button, a, [data-local-control]") !== null);

    const handleKeyDown = (e: KeyboardEvent) => {
      if (isLocalControl(e.target) || e.repeat || e.key === "Tab" || e.key === "Escape") return;
      if (!temPermissao("controle")) return;
      if (!dcInputRef.current || dcInputRef.current.readyState !== "open") return;
      const code = e.code || e.key;
      if (pressedKeysRef.current.has(code)) return;
      e.preventDefault();
      const pressed = { key: e.key, ctrl: e.ctrlKey, alt: e.altKey, meta: e.metaKey };
      pressedKeysRef.current.set(code, pressed);
      sendInput({ tipo: "key_down", ...pressed });
    };

    const handleKeyUp = (e: KeyboardEvent) => {
      if (!temPermissao("controle")) return;
      const code = e.code || e.key;
      const pressed = pressedKeysRef.current.get(code);
      if (!pressed) return;
      e.preventDefault();
      sendInput({ tipo: "key_up", ...pressed });
      pressedKeysRef.current.delete(code);
    };

    const handleWindowBlur = () => releaseInputs();
    window.addEventListener("keydown", handleKeyDown);
    window.addEventListener("keyup", handleKeyUp);
    window.addEventListener("blur", handleWindowBlur);
    return () => {
      window.removeEventListener("keydown", handleKeyDown);
      window.removeEventListener("keyup", handleKeyUp);
      window.removeEventListener("blur", handleWindowBlur);
      releaseInputs();
    };
  }, [isActive, releaseInputs, sendInput]);

  const startMetricsCollection = useCallback((pc: RTCPeerConnection) => {
    if (metricsTimerRef.current !== null) return;

    metricsTimerRef.current = window.setInterval(async () => {
      try {
        const stats = await pc.getStats();
        let rtt = 0;
        let bytesReceived = 0;
        let count = 0;

        for (const report of stats.values()) {
          if (report.type === "candidate-pair" && (report as any).currentRoundTripTime !== undefined) {
            rtt += (report as any).currentRoundTripTime * 1000;
            count++;
          }
          if (report.type === "inbound-rtp" && report.kind === "video") {
            bytesReceived += report.bytesReceived;
          }
        }

        const avgLatency = count > 0 ? Math.round(rtt / count) : null;
        const quality: SessionMetrics["quality"] =
          avgLatency === null
            ? null
            : avgLatency < 50
              ? "excelente"
              : avgLatency < 120
                ? "boa"
                : avgLatency < 250
                  ? "regular"
                  : "ruim";

        setMetrics((prev) => ({
          ...prev,
          latency: avgLatency,
          quality,
          bytesReceived,
        }));
      } catch {
        // falha silenciosa ao coletar métricas
      }
    }, 2000);
  }, []);

  const getMouseCoordinates = (e: React.PointerEvent<HTMLImageElement>) => {
    const img = imgRef.current;
    if (!img) return null;
    const rect = img.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return null;
    const x = (e.clientX - rect.left) / rect.width;
    const y = (e.clientY - rect.top) / rect.height;
    return { x, y };
  };

  const mouseButton = (button: number) => {
    if (button === 0) return "left";
    if (button === 1) return "middle";
    if (button === 2) return "right";
    return null;
  };

  const sendPointerUp = (e: React.PointerEvent<HTMLImageElement>) => {
    if (!temPermissao("controle")) return;
    const pressed = pressedButtonsRef.current.get(e.pointerId);
    if (!pressed) return;
    const coordinates = getMouseCoordinates(e) ?? pressed;
    sendInput({
      tipo: "mouse_up",
      botao: pressed.button,
      x: coordinates.x,
      y: coordinates.y,
    });
    pressedButtonsRef.current.delete(e.pointerId);
  };

  // ---- Transferencia de Arquivos ----

  const solicitarListaArquivos = useCallback(() => {
    if (!temPermissao("arquivos")) return;
    const dc = dcArquivosRef.current;
    if (dc?.readyState === "open") {
      dc.send(JSON.stringify({ tipo: "arquivo_lista_request", host_id: hostId }));
      dc.send(JSON.stringify({ tipo: "monitor_lista_request" }));
    }
  }, [hostId]);

  const trocarMonitor = useCallback((monitorId: number) => {
    if (!temPermissao("controle")) return;
    const dc = dcArquivosRef.current;
    if (dc?.readyState !== "open") return;
    dc.send(JSON.stringify({ tipo: "monitor_trocar_request", monitor_id: monitorId }));
    setSelectedDisplayId(monitorId);
  }, []);

  const iniciarDownload = useCallback((arquivoId: string, nomeArquivo: string, tamanho: number) => {
    if (!temPermissao("arquivos")) return;
    const dc = dcArquivosRef.current;
    if (dc?.readyState !== "open") return;
    const idTransfer = `dl-${Date.now()}`;
    setTransferencias((prev) => [...prev, { id: idTransfer, nome: nomeArquivo, tipo: "download", status: "transferindo", percentual: 0, velocidade: "—" }]);
    dc.send(JSON.stringify({ tipo: "arquivo_download_request", arquivo_id: arquivoId, offset: 0, tamanho: 64 * 1024 }));
  }, []);

  const cancelarTransferencia = useCallback((id: string) => {
    const dc = dcArquivosRef.current;
    if (dc?.readyState !== "open") return;
    setTransferencias((prev) => prev.map((t) => t.id === id ? { ...t, status: "cancelado" } : t));
    dc.send(JSON.stringify({ tipo: "arquivo_cancel_request", arquivo_id: id }));
  }, []);

  const iniciarUploadChunks = useCallback((arquivoId: string, arquivo: File) => {
    if (!temPermissao("arquivos")) return;
    const dc = dcArquivosRef.current;
    if (dc?.readyState !== "open") return;
    const tamanhoChunk = 64 * 1024;
    let offset = 0;
    const total = arquivo.size;
    const idTransfer = `ul-${Date.now()}`;
    setTransferencias((prev) => [...prev, { id: idTransfer, nome: arquivo.name, tipo: "upload", status: "transferindo", percentual: 0, velocidade: "—" }]);

    const enviarProximo = () => {
      if (offset >= total) {
        dc.send(JSON.stringify({ tipo: "arquivo_upload_concluido", arquivo_id: arquivoId, sucesso: true }));
        return;
      }
      const chunk = arquivo.slice(offset, offset + tamanhoChunk);
      const reader = new FileReader();
      reader.onload = (ev) => {
        const dados = new Uint8Array(ev.target!.result as ArrayBuffer);
        dc.send(JSON.stringify({
          tipo: "arquivo_upload_chunk",
          arquivo_id: arquivoId,
          offset,
          tamanho: dados.length,
          dados: Array.from(dados),
        }));
        offset += dados.length;
        const pct = Math.round((offset / total) * 100);
        setTransferencias((prev) => prev.map((t) => t.id === idTransfer ? { ...t, percentual: pct } : t));
        if (offset < total) {
          setTimeout(enviarProximo, 10);
        }
      };
      reader.readAsArrayBuffer(chunk);
    };

    dc.send(JSON.stringify({ tipo: "arquivo_upload_offer", arquivo_id: arquivoId, nome: arquivo.name, tamanho: total }));
    enviarProximo();
  }, []);

  const enviarMensagemChat = useCallback((texto: string) => {
    const dc = dcChatRef.current;
    if (!dc || dc.readyState !== "open") return;
    const id = `msg-${Date.now()}`;
    dc.send(JSON.stringify({
      tipo: "chat_mensagem",
      id,
      texto,
      timestamp: Date.now(),
    }));
    setMensagensChat((prev) => [...prev, {
      id,
      texto,
      origem: "local",
      timestamp: Date.now(),
    }]);
  }, []);

  const handleArquivoSelecionadoParaUpload = (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0] ?? null;
    setArquivoParaUpload(file);
    if (file) {
      const idUpload = `ul-pre-${Date.now()}`;
      setTransferencias((prev) => [...prev, { id: idUpload, nome: file.name, tipo: "upload", status: "transferindo", percentual: 0, velocidade: "—" }]);
      // O upload real começa quando o host responde ao arquivo_upload_offer
      iniciarUploadChunks(idUpload, file);
    }
  };

  // ---- Gravação de Sessão ----

  const iniciarGravacao = useCallback(() => {
    if (gravando) return;
    if (!hasFrame || !imgRef.current) return;

    const img = imgRef.current;
    if (!img.complete || img.naturalWidth === 0 || img.naturalHeight === 0) {
      setStatusText("Não é possível gravar: imagem remota ainda não carregada.");
      return;
    }

    // Canvas offscreen para desenhar os frames
    const canvas = document.createElement("canvas");
    canvas.width = img.naturalWidth;
    canvas.height = img.naturalHeight;
    const ctx = canvas.getContext("2d");
    if (!ctx) {
      setStatusText("Falha ao iniciar gravação: contexto do canvas indisponível.");
      return;
    }

    gravacaoCanvasRef.current = canvas;
    gravacaoCtxRef.current = ctx;
    gravacaoDesenhandoRef.current = true;

    try {
      const stream = canvas.captureStream(24); // 24 fps
      const recorder = new MediaRecorder(stream, {
        mimeType: "video/webm; codecs=vp8",
        videoBitsPerSecond: 2_500_000,
      });
      mediaRecorderRef.current = recorder;
      recordedChunksRef.current = [];

      recorder.ondataavailable = (ev) => {
        if (ev.data && ev.data.size > 0) {
          recordedChunksRef.current.push(ev.data);
        }
      };

      recorder.onstop = () => {
        gravacaoDesenhandoRef.current = false;
        const blob = new Blob(recordedChunksRef.current, { type: "video/webm" });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = `bip-connect-gravacao-${hostId}-${new Date().toISOString().replace(/[:.]/g, "-")}.webm`;
        document.body.appendChild(a);
        a.click();
        document.body.removeChild(a);
        URL.revokeObjectURL(url);
        setGravando(false);
        setTempoGravacao(0);
        setStatusText("Gravação encerrada e salva.");
      };

      recorder.start(1000);
      gravacaoInicioRef.current = Date.now();
      setGravando(true);
      setTempoGravacao(0);

      // Timer do cronômetro
      gravacaoIntervalRef.current = window.setInterval(() => {
        setTempoGravacao(Date.now() - gravacaoInicioRef.current);
      }, 1000);

      // Loop de desenho: copia cada frame da imagem remota para o canvas
      const desenhar = () => {
        if (!gravacaoDesenhandoRef.current) return;
        if (!gravacaoCanvasRef.current || !gravacaoCtxRef.current) return;
        if (!imgRef.current || !imgRef.current.complete) {
          gravacaoIntervalRef.current = window.requestAnimationFrame(desenhar);
          return;
        }
        gravacaoCtxRef.current.drawImage(imgRef.current, 0, 0);
        gravacaoIntervalRef.current = window.requestAnimationFrame(desenhar);
      };
      gravacaoIntervalRef.current = window.requestAnimationFrame(desenhar);

      setStatusText("Gravando sessão remota...");
    } catch (err) {
      setStatusText(`Erro ao iniciar gravação: ${err instanceof Error ? err.message : String(err)}`);
      gravacaoDesenhandoRef.current = false;
      gravacaoCanvasRef.current = null;
      gravacaoCtxRef.current = null;
      mediaRecorderRef.current = null;
    }
  }, [gravando, hasFrame, hostId]);

  const pararGravacao = useCallback(() => {
    if (!gravando) return;
    gravacaoDesenhandoRef.current = false;
    if (gravacaoIntervalRef.current !== null) {
      window.cancelAnimationFrame(gravacaoIntervalRef.current);
      gravacaoIntervalRef.current = null;
    }
    const recorder = mediaRecorderRef.current;
    if (recorder && recorder.state !== "inactive") {
      recorder.stop();
    }
    mediaRecorderRef.current = null;
    gravacaoCanvasRef.current = null;
    gravacaoCtxRef.current = null;
    setGravando(false);
    setTempoGravacao(0);
  }, [gravando]);

  const toggleGravacao = useCallback(() => {
    if (gravando) {
      pararGravacao();
    } else {
      iniciarGravacao();
    }
  }, [gravando, pararGravacao, iniciarGravacao]);

  const formatarTamanho = (bytes: number) => {
    if (bytes === 0) return "0 B";
    const k = 1024;
    const sizes = ["B", "KB", "MB", "GB"];
    const i = Math.floor(Math.log(bytes) / Math.log(k));
    return `${parseFloat((bytes / Math.pow(k, i)).toFixed(2))} ${sizes[i]}`;
  };

  const qualityColor = (q: SessionMetrics["quality"] | null) => {
    switch (q) {
      case "excelente": return "#42cf9a";
      case "boa": return "#a3d97a";
      case "regular": return "#ffc66d";
      case "ruim": return "#f27b86";
      default: return "#91a0b8";
    }
  };

  const stageMessage = status === "connected"
    ? "Aguardando imagem do host"
    : status === "failed"
      ? "Não foi possível conectar"
      : status === "disconnected"
        ? "A conexão foi interrompida"
        : statusText;

  const sessionClasses = [
    "remote-session",
    fullscreen ? "remote-stage--fullscreen" : "",
    compact ? "session-view--compact" : "",
  ].filter(Boolean).join(" ");

  return (
    <div className={sessionClasses}>
      <header className={`remote-toolbar${fullscreen ? " remote-toolbar--fullscreen" : ""}`}>
        <div className="remote-toolbar__device">
          <span className="device-avatar" aria-hidden="true">{hostId.slice(0, 1).toUpperCase()}</span>
          <span className="remote-toolbar__identity">
            <strong>{hostId}</strong>
            <small>{hostname || "Sessão de suporte remoto"}</small>
          </span>
          <span className={`remote-status remote-status--${status}`}>
            <span className={`status-dot${status === "connecting" ? " status-dot--busy" : ""}`} />
            {statusText}
          </span>
          {displays.length > 0 && (
            <div className="remote-display-select">
              <span className="remote-display-select__label">Monitor</span>
              {displays.map((d) => (
                <button
                  key={d.id}
                  type="button"
                  className={`remote-display-select__item${d.id === selectedDisplayId ? " remote-display-select__item--active" : ""}${!d.active ? " remote-display-select__item--inactive" : ""}`}
                  onClick={() => trocarMonitor(d.id)}
                  disabled={!d.active}
                  title={d.name}
                >
                  {d.id}
                </button>
              ))}
            </div>
          )}
          <span className="remote-route">Rota<strong>{routeLabel}</strong></span>
          {metrics.latency !== null && (
            <span className="remote-metrics">
              <span className="status-dot" style={{ background: qualityColor(metrics.quality) }} />
              <span>{metrics.latency}ms</span>
              {metrics.fps !== null && <span>· {metrics.fps} fps</span>}
              {metrics.bytesReceived !== null && <span>· {(metrics.bytesReceived / 1024).toFixed(1)} KB</span>}
            </span>
          )}
        </div>

        <div className="remote-toolbar__actions">
          <label className="remote-toggle">
            <input
              type="checkbox"
              checked={forceRelay}
              onChange={(e) => setForceRelay(e.target.checked)}
            />
            Forçar TURN
          </label>
          <button className="button button--secondary button--compact" onClick={() => setFullscreen((prev) => !prev)}>
            {fullscreen ? "Sair tela cheia" : "Tela cheia"}
          </button>
          <button className="button button--secondary button--compact" onClick={() => setCompact((prev) => !prev)}>
            {compact ? "Normal" : "Compacto"}
          </button>
          <button className="button button--secondary button--compact" onClick={() => { solicitarListaArquivos(); setAbrirPainelArquivos(true); }}>
            📁 Arquivos
          </button>
          <button className="button button--secondary button--compact" onClick={() => setAbrirPainelChat(!abrirPainelChat)}>
            💬 Chat
          </button>
          <button
            className={`button button--compact${gravando ? " button--danger" : " button--secondary"}`}
            onClick={toggleGravacao}
            title={gravando ? "Parar gravação" : "Iniciar gravação"}
          >
            {gravando ? "⏹ Gravação" : "● Gravar"}
          </button>
          <button className="button button--secondary button--compact" onClick={() => setReconnectSeq((n) => n + 1)}>
            ↻ Reconectar
          </button>
          <button className="button remote-close button--compact" onClick={onClose}>Encerrar sessão</button>
        </div>
      </header>

      <div className={`remote-stage${fullscreen ? " remote-stage--fullscreen" : ""}`} aria-live="polite">
        {!hasFrame && (
          <div className={`remote-empty${status === "failed" || status === "disconnected" ? " remote-empty--error" : ""}`} role="status">
            <span className="remote-empty__icon" aria-hidden="true">{status === "connected" ? "◌" : "↗"}</span>
            <strong>{stageMessage}</strong>
            <span>
              {status === "failed" || status === "disconnected"
                ? "Confira a conexão do host ou tente reconectar."
                : "A tela será exibida aqui assim que o host estiver pronto."}
            </span>
          </div>
        )}
        <img
          ref={imgRef}
          className={hasFrame ? "remote-screen" : "remote-screen remote-screen--hidden"}
          tabIndex={0}
          draggable={false}
          alt={`Tela remota de ${hostId}`}
          onPointerMove={(e) => {
            if (!temPermissao("controle")) return;
            const coordinates = getMouseCoordinates(e);
            if (!coordinates) return;
            for (const [pointerId, pressed] of pressedButtonsRef.current) {
              if (pointerId === e.pointerId) {
                pressedButtonsRef.current.set(pointerId, { ...pressed, ...coordinates });
              }
            }
            const now = Date.now();
            if (now - lastMouseSentRef.current > 30) {
              lastMouseSentRef.current = now;
              sendInput({ tipo: "mover", ...coordinates });
            }
          }}
          onPointerDown={(e) => {
            if (!temPermissao("controle")) return;
            const button = mouseButton(e.button);
            const coordinates = getMouseCoordinates(e);
            if (!button || !coordinates) return;
            e.preventDefault();
            e.currentTarget.setPointerCapture(e.pointerId);
            pressedButtonsRef.current.set(e.pointerId, { button, ...coordinates });
            sendInput({ tipo: "mouse_down", botao: button, ...coordinates });
          }}
          onPointerUp={sendPointerUp}
          onPointerCancel={sendPointerUp}
          onWheel={(e) => {
            if (!temPermissao("controle")) return;
            e.preventDefault();
            sendInput({ tipo: "mouse_wheel", delta: e.deltaY < 0 ? 1 : -1 });
          }}
          onContextMenu={(e) => e.preventDefault()}
        />

        {/* Indicador de gravação ativa */}
        {gravando && (
          <div className="gravacao-indicator">
            <span className="gravacao-dot" aria-hidden="true">●</span>
            <span className="gravacao-tempo">{new Date(tempoGravacao).toISOString().substr(11, 8)}</span>
          </div>
        )}
      </div>

      {/* Painel de Transferencia de Arquivos */}
      {abrirPainelArquivos && (
        <div className="arquivos-panel-overlay" onClick={() => setAbrirPainelArquivos(false)}>
          <div className="arquivos-panel" onClick={(e) => e.stopPropagation()}>
            <div className="arquivos-panel__header">
              <h3>Transferencia de Arquivos</h3>
              <button className="button button--secondary button--compact" onClick={() => setAbrirPainelArquivos(false)}>Fechar</button>
            </div>

            <div className="arquivos-panel__tabs">
              <button className={`arquivos-tab${arquivoSelecionado === "host" ? " arquivos-tab--active" : ""}`} onClick={() => { setArquivoSelecionado("host"); solicitarListaArquivos(); }}>
                Do Host (download)
              </button>
              <button className={`arquivos-tab${arquivoSelecionado === "upload" ? " arquivos-tab--active" : ""}`} onClick={() => setArquivoSelecionado("upload")}>
                Para o Host (upload)
              </button>
            </div>

            {arquivoSelecionado === "host" && (
              <section className="arquivos-lista">
                <h4>Arquivos disponíveis no host</h4>
                {arquivosHost.length === 0 ? (
                  <p className="arquivos-vazio">Nenhum arquivo encontrado. Clique para atualizar a lista.</p>
                ) : (
                  <table className="arquivos-table">
                    <thead>
                      <tr><th>Arquivo</th><th>Tamanho</th><th>Status</th><th className="arquivos-action">Ação</th></tr>
                    </thead>
                    <tbody>
                      {arquivosHost.map((a) => (
                        <tr key={a.id}>
                          <td>{a.nome}</td>
                          <td>{formatarTamanho(a.tamanho)}</td>
                          <td><span className={`badge ${a.status === "disponivel" ? "badge--online" : "badge--neutral"}`}>{a.status}</span></td>
                          <td className="arquivos-action">
                            <button className="button button--primary button--compact" onClick={() => iniciarDownload(a.id, a.nome, a.tamanho)}>Baixar</button>
                          </td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                )}
              </section>
            )}

            {arquivoSelecionado === "upload" && (
              <section className="arquivos-upload">
                <h4>Enviar arquivo para o host</h4>
                <label className="arquivos-upload-label">
                  <input type="file" onChange={handleArquivoSelecionadoParaUpload} />
                  {arquivoParaUpload ? `Selecionado: ${arquivoParaUpload.name} (${formatarTamanho(arquivoParaUpload.size)})` : "Escolher arquivo..."}
                </label>
              </section>
            )}

            <div className="arquivos-transferencias">
              <h4>Transferências em andamento</h4>
              {transferencias.length === 0 ? (
                <p className="arquivos-vazio">Nenhuma transferência recente.</p>
              ) : (
                <div className="arquivos-transfer-list">
                  {transferencias.map((t) => (
                    <div key={t.id} className={`arquivos-item ${t.status === "concluido" ? "arquivos-item--ok" : t.status === "erro" ? "arquivos-item--erro" : ""}`}>
                      <div className="arquivos-item__info">
                        <strong>{t.nome}</strong>
                        <span className="arquivos-item__tipo">{t.tipo === "download" ? "⬇ Download" : "⬆ Upload"}</span>
                      </div>
                      <div className="arquivos-item__progress">
                        <div className="arquivos-bar">
                          <div className="arquivos-bar__fill" style={{ width: `${t.percentual}%` }} />
                        </div>
                        <span>{t.percentual}% · {t.status}</span>
                      </div>
                      {t.status === "transferindo" && (
                        <button className="button button--danger-ghost button--compact" onClick={() => cancelarTransferencia(t.id)}>Cancelar</button>
                      )}
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        </div>
      )}

      {/* Painel de Chat de Texto */}
      {abrirPainelChat && (
        <div className="chat-panel-overlay" onClick={() => setAbrirPainelChat(false)}>
          <div className="chat-panel" onClick={(e) => e.stopPropagation()}>
            <div className="chat-panel__header">
              <h3>Chat</h3>
              <button className="button button--secondary button--compact" onClick={() => setAbrirPainelChat(false)}>Fechar</button>
            </div>

            <div className="chat-mensagens">
              {mensagensChat.length === 0 ? (
                <p className="chat-vazio">Nenhuma mensagem ainda. Inicie a conversa.</p>
              ) : (
                <div className="chat-lista">
                  {mensagensChat.map((m) => (
                    <div key={m.id} className={`chat-mensagem ${m.origem === "local" ? "chat-mensagem--local" : "chat-mensagem--remoto"}`}>
                      <div className="chat-mensagem__texto">{m.texto}</div>
                      <span className="chat-mensagem__meta">
                        {m.origem === "local" ? "Você" : hostname}
                        <small>{new Date(m.timestamp).toLocaleTimeString([], { hour: "2-digit", minute: "2-digit" })}</small>
                      </span>
                    </div>
                  ))}
                </div>
              )}
            </div>

            <div className="chat-input">
              <input
                type="text"
                value={textoChat}
                placeholder="Digite uma mensagem..."
                onChange={(e) => setTextoChat(e.target.value)}
                onKeyDown={(e) => {
                  if (e.key === "Enter") {
                    e.preventDefault();
                    if (textoChat.trim()) {
                      enviarMensagemChat(textoChat.trim());
                      setTextoChat("");
                    }
                  }
                }}
                disabled={!dcChatRef.current || dcChatRef.current.readyState !== "open"}
              />
              <button className="button button--primary button--compact" onClick={() => {
                if (textoChat.trim()) {
                  enviarMensagemChat(textoChat.trim());
                  setTextoChat("");
                }
              }} disabled={!dcChatRef.current || dcChatRef.current.readyState !== "open" || !textoChat.trim()}>
                Enviar
              </button>
            </div>
          </div>
        </div>
      )}

      </div>
  );
}
