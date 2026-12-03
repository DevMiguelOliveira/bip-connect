import { useCallback, useEffect, useRef, useState } from "react";
import { AdminService } from "../../bindings/changeme";

interface RemoteSessionTabProps {
  hostId: string;
  hostname: string;
  isActive: boolean;
  onClose: () => void;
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

export default function RemoteSessionTab({
  hostId,
  hostname,
  isActive,
  onClose,
}: RemoteSessionTabProps) {
  const imgRef = useRef<HTMLImageElement | null>(null);
  const wsRef = useRef<WebSocket | null>(null);
  const pcRef = useRef<RTCPeerConnection | null>(null);
  const dcInputRef = useRef<RTCDataChannel | null>(null);
  const relayActiveRef = useRef(false);
  const lastObjectUrlRef = useRef<string | null>(null);
  const lastMouseSentRef = useRef<number>(0);
  const pressedKeysRef = useRef(new Map<string, PressedKey>());
  const pressedButtonsRef = useRef(new Map<number, PressedPointerButton>());

  const [status, setStatus] = useState<SessionStatus>("connecting");
  const [statusText, setStatusText] = useState("Iniciando sinalização...");
  const [hasFrame, setHasFrame] = useState(false);
  const [routeLabel, setRouteLabel] = useState("—");
  const [forceRelay, setForceRelay] = useState(false);
  const [reconnectSeq, setReconnectSeq] = useState(0);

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
          };

          // Canal dedicado de mouse, teclado e scroll.
          dcInputRef.current = pc.createDataChannel("input");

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
      if (!dcInputRef.current || dcInputRef.current.readyState !== "open") return;
      const code = e.code || e.key;
      if (pressedKeysRef.current.has(code)) return;
      e.preventDefault();
      const pressed = { key: e.key, ctrl: e.ctrlKey, alt: e.altKey, meta: e.metaKey };
      pressedKeysRef.current.set(code, pressed);
      sendInput({ tipo: "key_down", ...pressed });
    };

    const handleKeyUp = (e: KeyboardEvent) => {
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

  const stageMessage = status === "connected"
    ? "Aguardando imagem do host"
    : status === "failed"
      ? "Não foi possível conectar"
      : status === "disconnected"
        ? "A conexão foi interrompida"
        : statusText;

  return (
    <div className="remote-session">
      <header className="remote-toolbar">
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
          <span className="remote-route">Rota<strong>{routeLabel}</strong></span>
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
          <button className="button button--secondary button--compact" onClick={() => setReconnectSeq((n) => n + 1)}>
            ↻ Reconectar
          </button>
          <button className="button remote-close button--compact" onClick={onClose}>Encerrar sessão</button>
        </div>
      </header>

      <div className="remote-stage" aria-live="polite">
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
            e.preventDefault();
            sendInput({ tipo: "mouse_wheel", delta: e.deltaY < 0 ? 1 : -1 });
          }}
          onContextMenu={(e) => e.preventDefault()}
        />
      </div>
    </div>
  );
}