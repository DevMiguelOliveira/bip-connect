import { useCallback, useEffect, useRef, useState } from "react";
import { AdminService } from "../../bindings/changeme";

interface RemoteSessionTabProps {
  hostId: string;
  hostname: string;
  isActive: boolean;
  onClose: () => void;
}

type SessionStatus = "connecting" | "connected" | "failed" | "disconnected";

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

  const [status, setStatus] = useState<SessionStatus>("connecting");
  const [statusText, setStatusText] = useState("Iniciando sinalização...");
  const [routeLabel, setRouteLabel] = useState("—");
  const [forceRelay, setForceRelay] = useState(false);
  const [reconnectSeq, setReconnectSeq] = useState(0);

  const cleanup = useCallback(() => {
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
  }, []);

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
            setStatus("failed");
            setStatusText("Falha na sinalização WebSocket");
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
          };

          // Canal dedicado de mouse, teclado e scroll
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

          if (msg.tipo === "answer") {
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

  // Captura teclado apenas quando esta aba de sessão está em foco
  useEffect(() => {
    if (!isActive) return;

    const handleKeyDown = (e: KeyboardEvent) => {
      const tag = (document.activeElement as HTMLElement | null)?.tagName;
      if (tag === "INPUT" || tag === "TEXTAREA") return;
      if (!dcInputRef.current || dcInputRef.current.readyState !== "open") return;
      e.preventDefault();
      sendInput({ tipo: "tecla", tecla: e.key });
    };

    window.addEventListener("keydown", handleKeyDown);
    return () => window.removeEventListener("keydown", handleKeyDown);
  }, [isActive, sendInput]);

  const sendMouse = (tipo: string, e: React.MouseEvent<HTMLImageElement>) => {
    const img = imgRef.current;
    if (!img) return;
    const rect = img.getBoundingClientRect();
    if (rect.width === 0 || rect.height === 0) return;
    const x = (e.clientX - rect.left) / rect.width;
    const y = (e.clientY - rect.top) / rect.height;
    sendInput({ tipo, x, y });
  };

  const badgeColor =
    status === "connected"
      ? "#15803d"
      : status === "connecting"
        ? "#b45309"
        : "#b91c1c";

  return (
    <div style={{ display: "flex", flexDirection: "column", height: "calc(100vh - 58px)" }}>
      {/* Barra de controle da sessão */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "8px 16px",
          backgroundColor: "#0b1120",
          borderBottom: "1px solid #1e293b",
          fontSize: 13,
          gap: 12,
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 10 }}>
          <strong>{hostId}</strong>
          {hostname && <span style={{ color: "#64748b" }}>({hostname})</span>}
          <span
            style={{
              padding: "2px 10px",
              borderRadius: 999,
              backgroundColor: badgeColor,
              color: "#fff",
              fontSize: 12,
            }}
          >
            {statusText}
          </span>
          <span style={{ color: "#94a3b8", fontSize: 12 }}>Rota: {routeLabel}</span>
        </div>

        <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
          <label style={{ display: "flex", alignItems: "center", gap: 6, cursor: "pointer" }}>
            <input
              type="checkbox"
              checked={forceRelay}
              onChange={(e) => setForceRelay(e.target.checked)}
            />
            Forçar TURN
          </label>
          <button
            onClick={() => setReconnectSeq((n) => n + 1)}
            style={{
              padding: "4px 12px",
              borderRadius: 6,
              border: "1px solid #475569",
              backgroundColor: "#1e293b",
              color: "#f8fafc",
              cursor: "pointer",
              fontSize: 12,
            }}
          >
            Reconectar
          </button>
          <button
            onClick={onClose}
            style={{
              padding: "4px 12px",
              borderRadius: 6,
              border: "none",
              backgroundColor: "#dc2626",
              color: "#fff",
              cursor: "pointer",
              fontSize: 12,
              fontWeight: 600,
            }}
          >
            Encerrar Sessão
          </button>
        </div>
      </div>

      {/* Área de visualização remota */}
      <div
        style={{
          flex: 1,
          backgroundColor: "#020617",
          display: "flex",
          justifyContent: "center",
          alignItems: "center",
          overflow: "hidden",
        }}
      >
        <img
          ref={imgRef}
          draggable={false}
          alt={`Tela remota de ${hostId}`}
          style={{
            maxWidth: "100%",
            maxHeight: "100%",
            objectFit: "contain",
            cursor: "crosshair",
            userSelect: "none",
          }}
          onMouseMove={(e) => {
            const now = Date.now();
            if (now - lastMouseSentRef.current > 30) {
              lastMouseSentRef.current = now;
              sendMouse("mover", e);
            }
          }}
          onMouseDown={(e) => {
            e.preventDefault();
            if (e.button === 0) sendMouse("clicar_esquerdo", e);
            if (e.button === 2) sendMouse("clicar_direito", e);
          }}
          onWheel={(e) => {
            e.preventDefault();
            sendInput({ tipo: "mouse_wheel", delta: e.deltaY < 0 ? 120 : -120 });
          }}
          onContextMenu={(e) => e.preventDefault()}
        />
      </div>
    </div>
  );
}