import { DurableObject } from "cloudflare:workers";

const FALLBACK_STUN_SERVERS = [
  { urls: ["stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"] },
];

const CORS_HEADERS = {
  "Access-Control-Allow-Origin": "*",
  "Access-Control-Allow-Methods": "GET, OPTIONS",
  "Access-Control-Allow-Headers": "Authorization, Content-Type",
};

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      ...CORS_HEADERS,
      "Content-Type": "application/json",
      "Cache-Control": "no-store",
    },
  });
}

// Compara tokens em tempo constante para mitigar ataques de temporização.
function constantTimeEqual(a, b) {
  const enc = new TextEncoder();
  const bufA = enc.encode(a);
  const bufB = enc.encode(b);
  if (bufA.byteLength !== bufB.byteLength) {
    return false;
  }
  return crypto.subtle.timingSafeEqual(bufA, bufB);
}

// Valida o token via cabeçalho Authorization Bearer (ou query string ?token= para WebSockets de navegador).
function isAuthorized(request, env, allowQueryToken = false) {
  if (!env.SIGNAL_AUTH_TOKEN) {
    return true;
  }

  const authHeader = request.headers.get("Authorization") || "";
  if (authHeader.startsWith("Bearer ")) {
    const token = authHeader.slice(7);
    if (constantTimeEqual(token, env.SIGNAL_AUTH_TOKEN)) {
      return true;
    }
  }

  if (allowQueryToken) {
    const url = new URL(request.url);
    const queryToken = url.searchParams.get("token") || "";
    if (queryToken && constantTimeEqual(queryToken, env.SIGNAL_AUTH_TOKEN)) {
      return true;
    }
  }

  return false;
}

// SignalingRoom centraliza presença de agentes, roteamento SDP/ICE e auditoria em SQLite.
export class SignalingRoom extends DurableObject {
  constructor(ctx, env) {
    super(ctx, env);

    // Responde keepalives de texto sem acordar o Durable Object da hibernação.
    this.ctx.setWebSocketAutoResponse(new WebSocketRequestResponsePair("ping", "pong"));

    this.ctx.blockConcurrencyWhile(async () => {
      this.ctx.storage.sql.exec(`
        CREATE TABLE IF NOT EXISTS audit_logs (
          id INTEGER PRIMARY KEY AUTOINCREMENT,
          session_id TEXT NOT NULL UNIQUE,
          controller_id TEXT NOT NULL,
          host_id TEXT NOT NULL,
          started_at TEXT NOT NULL,
          ended_at TEXT,
          status TEXT NOT NULL
        );
        CREATE INDEX IF NOT EXISTS idx_audit_started_at ON audit_logs (started_at DESC);
      `);
    });
  }

  async fetch(request) {
    const url = new URL(request.url);

    if (url.pathname === "/hosts") {
      return this.handleListHosts();
    }

    if (url.pathname === "/audit") {
      const limitParam = Number(url.searchParams.get("limit") || "100");
      const limit = Math.min(Math.max(Number.isFinite(limitParam) ? limitParam : 100, 1), 500);
      return this.handleListAudit(limit);
    }

    if (url.pathname === "/ws") {
      return this.handleWebSocketUpgrade(request, url);
    }

    return jsonResponse({ error: "not_found" }, 404);
  }

  handleListHosts() {
    const hostSockets = this.ctx.getWebSockets("role:host");
    const hosts = [];

    for (const ws of hostSockets) {
      const meta = ws.deserializeAttachment();
      if (meta && meta.id) {
        hosts.push({
          id: meta.id,
          hostname: meta.hostname || meta.id,
          connectedAt: meta.connectedAt || null,
          status: "online",
        });
      }
    }

    hosts.sort((a, b) => a.id.localeCompare(b.id));
    return jsonResponse({ count: hosts.length, hosts });
  }

  handleListAudit(limit) {
    const rows = this.ctx.storage.sql
      .exec(
        `SELECT session_id, controller_id, host_id, started_at, ended_at, status
         FROM audit_logs
         ORDER BY id DESC
         LIMIT ?`,
        limit
      )
      .toArray();

    return jsonResponse({ count: rows.length, logs: rows });
  }

  handleWebSocketUpgrade(request, url) {
    if (request.headers.get("Upgrade") !== "websocket") {
      return jsonResponse({ error: "websocket_upgrade_required" }, 426);
    }

    const peerId = (url.searchParams.get("id") || "").trim();
    if (!peerId) {
      return jsonResponse({ error: "missing_id_param" }, 400);
    }

    const rawRole = (url.searchParams.get("role") || "host").trim().toLowerCase();
    const role = rawRole === "controller" ? "controller" : "host";
    const hostname = (url.searchParams.get("hostname") || peerId).trim();

    // Encerra sessões anteriores com o mesmo peerId para evitar duplicidade no roteamento.
    for (const existing of this.ctx.getWebSockets(peerId)) {
      try {
        existing.close(1000, "replaced_by_new_connection");
      } catch {}
    }

    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);

    // Persiste metadados no socket para sobreviver à hibernação do Durable Object.
    server.serializeAttachment({
      id: peerId,
      role,
      hostname,
      connectedAt: new Date().toISOString(),
      activeSessionId: null,
    });

    this.ctx.acceptWebSocket(server, [peerId, `role:${role}`]);
    return new Response(null, { status: 101, webSocket: client });
  }

  async webSocketMessage(ws, message) {
    if (typeof message !== "string") return;

    let payload;
    try {
      payload = JSON.parse(message);
    } catch {
      return;
    }

    const meta = ws.deserializeAttachment() || {};
    const senderId = meta.id || this.ctx.getTags(ws)[0] || "";
    payload.de = senderId;

    if (payload.tipo === "session_end") {
      this.closeActiveAuditSession(ws, meta, "completed");
      return;
    }

    if (!payload.para) return;

    const targets = this.ctx.getWebSockets(payload.para);
    if (targets.length === 0) {
      // Informa imediatamente o solicitante quando o endpoint destino não está conectado.
      try {
        ws.send(
          JSON.stringify({
            de: "system",
            para: senderId,
            tipo: "error",
            dados: { code: "peer_offline", target: payload.para },
          })
        );
      } catch {}
      return;
    }

    // Registra o início de sessão na tabela de auditoria ao encaminhar uma oferta SDP.
    if (payload.tipo === "offer") {
      this.closeActiveAuditSession(ws, meta, "replaced");
      const sessionId = crypto.randomUUID();
      const now = new Date().toISOString();

      this.ctx.storage.sql.exec(
        `INSERT INTO audit_logs (session_id, controller_id, host_id, started_at, status)
         VALUES (?, ?, ?, ?, 'active')`,
        sessionId,
        senderId,
        payload.para,
        now
      );

      meta.activeSessionId = sessionId;
      ws.serializeAttachment(meta);
    }

    const serialized = JSON.stringify(payload);
    for (const target of targets) {
      try {
        target.send(serialized);
      } catch {}
    }
  }

  closeActiveAuditSession(ws, meta, finalStatus) {
    if (!meta || !meta.activeSessionId) return;

    const now = new Date().toISOString();
    this.ctx.storage.sql.exec(
      `UPDATE audit_logs
       SET ended_at = ?, status = ?
       WHERE session_id = ? AND ended_at IS NULL`,
      now,
      finalStatus,
      meta.activeSessionId
    );

    meta.activeSessionId = null;
    try {
      ws.serializeAttachment(meta);
    } catch {}
  }

  async webSocketClose(ws, code, reason) {
    const meta = ws.deserializeAttachment();
    this.closeActiveAuditSession(ws, meta, "disconnected");
    try {
      ws.close(code, reason);
    } catch {}
  }

  async webSocketError(ws) {
    const meta = ws.deserializeAttachment();
    this.closeActiveAuditSession(ws, meta, "error");
    try {
      ws.close(1011, "websocket_error");
    } catch {}
  }
}

async function handleIceServers(env) {
  if (!env.TURN_KEY_ID || !env.TURN_KEY_API_TOKEN) {
    return jsonResponse({ iceServers: FALLBACK_STUN_SERVERS });
  }

  const cfEndpoint = `https://rtc.live.cloudflare.com/v1/turn/keys/${env.TURN_KEY_ID}/credentials/generate-ice-servers`;
  const cfResp = await fetch(cfEndpoint, {
    method: "POST",
    headers: {
      Authorization: `Bearer ${env.TURN_KEY_API_TOKEN}`,
      "Content-Type": "application/json",
    },
    body: JSON.stringify({ ttl: 3600 }),
  });

  if (!cfResp.ok) {
    return jsonResponse({ error: "turn_generation_failed" }, 502);
  }

  const data = await cfResp.json();
  return jsonResponse(data);
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    if (request.method === "OPTIONS") {
      return new Response(null, { status: 204, headers: CORS_HEADERS });
    }

    if (url.pathname === "/health") {
      return new Response("OK", { status: 200 });
    }

    if (url.pathname === "/ice-servers" && request.method === "GET") {
      if (!isAuthorized(request, env, false)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      return handleIceServers(env);
    }

    if ((url.pathname === "/hosts" || url.pathname === "/audit") && request.method === "GET") {
      if (!isAuthorized(request, env, false)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      const room = env.SIGNALING.get(env.SIGNALING.idFromName("default"));
      return room.fetch(request);
    }

    if (url.pathname === "/ws") {
      if (!isAuthorized(request, env, true)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      const room = env.SIGNALING.get(env.SIGNALING.idFromName("default"));
      return room.fetch(request);
    }

    return jsonResponse({ error: "not_found" }, 404);
  },
};