import { DurableObject } from "cloudflare:workers";
import { generateSecret, hashSecret, isAuthorized, matchesSecret } from "./auth.js";
import { requestTurnCredentials } from "./turn-credentials.js";

const FALLBACK_STUN_SERVERS = [
  { urls: ["stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"] },
];

// Configurações TURN disponíveis (suporta até 3 servidores TURN para fallback).
const TURN_CONFIGS = [
  { keyId: "TURN_KEY_ID", apiToken: "TURN_KEY_API_TOKEN", nome: "TURN Primário" },
  { keyId: "TURN_KEY_ID_2", apiToken: "TURN_KEY_API_TOKEN_2", nome: "TURN Secundário" },
  { keyId: "TURN_KEY_ID_3", apiToken: "TURN_KEY_API_TOKEN_3", nome: "TURN Terciário" },
];

// Cache de health check dos servidores TURN (5 minutos).
const turnHealthCache = new Map(); // chave = nome, valor: { saudavel: boolean, verificadoEm: number }
const TURN_HEALTH_INTERVAL_MS = 5 * 60 * 1000;

// Verifica se um servidor TURN está saudável tentando gerar credenciais.
async function verificarSaudeTurn(config, env) {
  const agora = Date.now();
  const cache = turnHealthCache.get(config.nome);
  if (cache && agora - cache.verificadoEm < TURN_HEALTH_INTERVAL_MS) {
    return cache.saudavel;
  }

  let saudavel = false;
  const keyId = env[config.keyId];
  const apiToken = env[config.apiToken];

  if (keyId && apiToken) {
    try {
      const endpoint = `https://rtc.live.cloudflare.com/v1/turn/keys/${keyId}/credentials/generate-ice-servers`;
      const resp = await fetch(endpoint, {
        method: "POST",
        headers: {
          Authorization: `Bearer ${apiToken}`,
          "Content-Type": "application/json",
        },
        body: JSON.stringify({ ttl: 300 }), // TTL curto para health check
        cf: { cacheEverything: false },
      });
      saudavel = resp.ok;
    } catch {
      saudavel = false;
    }
  }

  turnHealthCache.set(config.nome, { saudavel, verificadoEm: agora });
  return saudavel;
}

// Retorna servidores ICE ordenados: TURN saudáveis primeiro, depois STUN fallback.
async function getICEServersOrdenados(env) {
  const turnServers = [];

  // Verifica saúde de cada TURN configurado
  for (const config of TURN_CONFIGS) {
    const saudavel = await verificarSaudeTurn(config, env);
    if (saudavel) {
      const keyId = env[config.keyId];
      const apiToken = env[config.apiToken];
      try {
        const endpoint = `https://rtc.live.cloudflare.com/v1/turn/keys/${keyId}/credentials/generate-ice-servers`;
        const resp = await fetch(endpoint, {
          method: "POST",
          headers: {
            Authorization: `Bearer ${apiToken}`,
            "Content-Type": "application/json",
          },
          body: JSON.stringify({ ttl: TURN_CREDENTIAL_TTL_SECONDS }),
        });
        if (resp.ok) {
          const data = await resp.json();
          if (data.iceServers && Array.isArray(data.iceServers)) {
            turnServers.push(...data.iceServers);
          }
        }
      } catch {
        // Ignora erro individual, continua para próximo TURN
      }
    }
  }

  // Se nenhum TURN estiver saudável, retorna apenas STUN
  if (turnServers.length === 0) {
    return [...FALLBACK_STUN_SERVERS];
  }

  // TURNs saudáveis primeiro, seguidos de STUN como backup
  return [...turnServers, ...FALLBACK_STUN_SERVERS];
}

const ALLOWED_ORIGINS = [
  "http://localhost:5173",   // desenvolvimento local do Vite
  "http://127.0.0.1:5173",
  "https://bip-connect-admin.pages.dev",  // substitua pelo domínio real do Admin em produção
];

function corsHeadersFor(origin) {
  if (ALLOWED_ORIGINS.includes(origin)) {
    return {
      "Access-Control-Allow-Origin": origin,
      "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
      "Access-Control-Allow-Headers": "Authorization, Content-Type",
      "Access-Control-Allow-Credentials": "true",
    };
  }
  return {
    "Access-Control-Allow-Methods": "GET, POST, OPTIONS",
    "Access-Control-Allow-Headers": "Authorization, Content-Type",
  };
}

function jsonResponse(body, status = 200, headers = {}) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      "Content-Type": "application/json",
      "Cache-Control": "no-store",
      ...headers,
    },
  });
}

// currentOrigin é preenchido no início de cada requisição para que jsonResponse
// possa aplicar CORS dinâmico com base na origem do caller.
let currentOrigin = "";

function jsonResponse(body, status = 200) {
  return new Response(JSON.stringify(body), {
    status,
    headers: {
      ...corsHeadersFor(currentOrigin),
      "Content-Type": "application/json",
      "Cache-Control": "no-store",
    },
  });
}

// SignalingRoom centraliza presença de agentes, roteamento SDP/ICE e auditoria em SQLite.
export class SignalingRoom extends DurableObject {
  constructor(ctx, env) {
    super(ctx, env);
    this.env = env;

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
        CREATE TABLE IF NOT EXISTS host_credentials (
          host_id TEXT PRIMARY KEY,
          hostname TEXT NOT NULL,
          token_hash TEXT NOT NULL,
          created_at TEXT NOT NULL,
          revoked_at TEXT
        );
        CREATE TABLE IF NOT EXISTS host_enrollments (
          code_hash TEXT PRIMARY KEY,
          host_id TEXT NOT NULL UNIQUE,
          hostname TEXT NOT NULL,
          expires_at INTEGER NOT NULL
        );
        CREATE TABLE IF NOT EXISTS controller_ws_tickets (
          ticket_hash TEXT PRIMARY KEY,
          controller_id TEXT NOT NULL,
          host_id TEXT NOT NULL,
          expires_at INTEGER NOT NULL
        );
      `);
      const ticketColumns = this.ctx.storage.sql.exec("PRAGMA table_info(controller_ws_tickets)").toArray();
      if (!ticketColumns.some((column) => column.name === "host_id")) {
        this.ctx.storage.sql.exec(
          "ALTER TABLE controller_ws_tickets ADD COLUMN host_id TEXT NOT NULL DEFAULT ''"
        );
      }
      this.ctx.storage.sql.exec(`
        CREATE TABLE IF NOT EXISTS rate_limits (
          id INTEGER PRIMARY KEY AUTOINCREMENT,
          client_ip TEXT NOT NULL,
          endpoint TEXT NOT NULL,
          request_count INTEGER NOT NULL DEFAULT 1,
          window_start INTEGER NOT NULL,
          UNIQUE(client_ip, endpoint)
        );
        CREATE INDEX IF NOT EXISTS idx_rate_limits_ip_endpoint ON rate_limits (client_ip, endpoint);
      `);
    });
  }

  async fetch(request) {
    const url = new URL(request.url);
    const clientIp = request.headers.get("cf-connecting-ip") || "unknown";

    // Rate limiting: protege endpoints contra abuso e brute force.
    const rateLimitResult = await this.checkRateLimit(clientIp, url.pathname);
    if (rateLimitResult) {
      return rateLimitResult;
    }

    if (url.pathname === "/hosts") {
      if (!isAuthorized(request, this.env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      return this.handleListHosts();
    }

    if (url.pathname === "/managed-hosts" && request.method === "GET") {
      if (!isAuthorized(request, this.env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      return this.handleListManagedHosts();
    }

    if (url.pathname.startsWith("/managed-hosts/") && request.method === "DELETE") {
      if (!isAuthorized(request, this.env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      let hostId;
      try {
        hostId = decodeURIComponent(url.pathname.slice("/managed-hosts/".length));
      } catch {
        return jsonResponse({ error: "invalid_host_id" }, 400);
      }
      return this.handleRevokeHost(hostId);
    }

    if (url.pathname === "/audit") {
      if (!isAuthorized(request, this.env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      const limitParam = Number(url.searchParams.get("limit") || "100");
      const limit = Math.min(Math.max(Number.isFinite(limitParam) ? limitParam : 100, 1), 500);
      return this.handleListAudit(limit);
    }

    if (url.pathname === "/ice-servers" && request.method === "GET") {
      const hostId = (url.searchParams.get("host_id") || "").trim();
      const controllerAuthorized = isAuthorized(request, this.env.SIGNAL_CONTROLLER_AUTH_TOKEN);
      const hostAuthorized = hostId
        ? await this.isHostAuthorized(request, hostId)
        : isAuthorized(request, this.env.SIGNAL_HOST_AUTH_TOKEN);
      if (!controllerAuthorized && !hostAuthorized) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      return handleIceServers(this.env);
    }

    if (url.pathname === "/enrollments" && request.method === "POST") {
      if (!isAuthorized(request, this.env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      return this.handleCreateEnrollment(request);
    }

    if (url.pathname === "/ws-tickets" && request.method === "POST") {
      if (!isAuthorized(request, this.env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      return this.handleCreateWebSocketTicket(request);
    }

    if (url.pathname === "/enroll" && request.method === "POST") {
      return this.handleCompleteEnrollment(request);
    }

    if (url.pathname === "/ws") {
      return this.handleWebSocketUpgrade(request, url);
    }

    return jsonResponse({ error: "not_found" }, 404);
  }

  // Verifica rate limiting por IP e endpoint. Retorna uma resposta 429 se excedido, ou undefined se permitido.
  async checkRateLimit(clientIp, endpoint) {
    const now = Date.now();
    const windowMs = 60 * 1000; // janela de 1 minuto

    // Limites por endpoint (requisições por janela de 1 minuto).
    const limits = {
      "/enroll": 5,
      "/enrollments": 10,
      "/ws-tickets": 10,
      "/ice-servers": 30,
      "/ws": 10,
      "/hosts": 60,
      "/managed-hosts": 60,
      "/audit": 60,
    };

    const limit = limits[endpoint] ?? 60;

    let row;
    try {
      row = this.ctx.storage.sql
        .exec(
          `SELECT request_count, window_start FROM rate_limits
           WHERE client_ip = ? AND endpoint = ?`,
          clientIp,
          endpoint
        )
        .toArray()[0];
    } catch {
      return undefined; // se o banco falhar, não bloqueia (fail-open)
    }

    if (!row) {
      // Primeira requisição nesta janela.
      try {
        this.ctx.storage.sql.exec(
          `INSERT INTO rate_limits (client_ip, endpoint, request_count, window_start)
           VALUES (?, ?, 1, ?)`,
          clientIp,
          endpoint,
          now
        );
      } catch {}
      return undefined;
    }

    // Se a janela expirou, reinicia o contador.
    if (now - row.window_start >= windowMs) {
      try {
        this.ctx.storage.sql.exec(
          `UPDATE rate_limits
           SET request_count = 1, window_start = ?
           WHERE client_ip = ? AND endpoint = ?`,
          now,
          clientIp,
          endpoint
        );
      } catch {}
      return undefined;
    }

    // Janela ainda ativa: incrementa o contador.
    const nextCount = row.request_count + 1;
    if (nextCount > limit) {
      return jsonResponse(
        { error: "rate_limited", retry_after: Math.ceil((row.window_start + windowMs - now) / 1000) },
        429
      );
    }

    try {
      this.ctx.storage.sql.exec(
        `UPDATE rate_limits
         SET request_count = ?
         WHERE client_ip = ? AND endpoint = ?`,
        nextCount,
        clientIp,
        endpoint
      );
    } catch {}

    return undefined;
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

  handleListManagedHosts() {
    const onlineHostIds = new Set(
      this.ctx.getWebSockets("role:host")
        .map((socket) => socket.deserializeAttachment())
        .filter((meta) => meta && meta.id)
        .map((meta) => meta.id)
    );
    const rows = this.ctx.storage.sql
      .exec(
        `SELECT host_id, hostname, created_at, revoked_at
         FROM host_credentials
         ORDER BY created_at DESC`
      )
      .toArray();
    const hosts = rows.map((row) => ({
      id: row.host_id,
      hostname: row.hostname,
      createdAt: row.created_at,
      revokedAt: row.revoked_at,
      status: row.revoked_at ? "revoked" : onlineHostIds.has(row.host_id) ? "online" : "offline",
    }));

    return jsonResponse({ count: hosts.length, hosts });
  }

  handleRevokeHost(hostId) {
    if (!/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/.test(hostId)) {
      return jsonResponse({ error: "invalid_host_id" }, 400);
    }

    const now = new Date().toISOString();
    const exists = this.ctx.storage.sql
      .exec("SELECT host_id FROM host_credentials WHERE host_id = ?", hostId)
      .toArray().length > 0;
    if (!exists) {
      return jsonResponse({ error: "host_not_found" }, 404);
    }

    this.ctx.storage.sql.exec(
      "UPDATE host_credentials SET revoked_at = COALESCE(revoked_at, ?) WHERE host_id = ?",
      now,
      hostId
    );
    for (const socket of this.ctx.getWebSockets(hostId)) {
      try {
        socket.close(4003, "host_credential_revoked");
      } catch {}
    }

    return jsonResponse({ hostId, status: "revoked" });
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

  async isHostAuthorized(request, hostId) {
    const row = this.ctx.storage.sql
      .exec(
        `SELECT token_hash, revoked_at FROM host_credentials
         WHERE host_id = ? AND revoked_at IS NULL`,
        hostId
      )
      .toArray()[0];
    if (row) {
      const match = (request.headers.get("Authorization") || "").match(/^Bearer\s+(.+)$/i);
      const token = match ? match[1].trim() : "";
      return token ? matchesSecret(token, row.token_hash) : false;
    }

    const revoked = this.ctx.storage.sql
      .exec("SELECT host_id FROM host_credentials WHERE host_id = ? AND revoked_at IS NOT NULL", hostId)
      .toArray()[0];
    if (revoked) {
      return false;
    }

    return isAuthorized(request, this.env.SIGNAL_HOST_AUTH_TOKEN);
  }

  async handleCreateEnrollment(request) {
    let payload;
    try {
      payload = await request.json();
    } catch {
      return jsonResponse({ error: "invalid_json" }, 400);
    }
    if (!payload || typeof payload !== "object" || Array.isArray(payload)) {
      return jsonResponse({ error: "invalid_json" }, 400);
    }

    const hostId = typeof payload.hostId === "string" ? payload.hostId.trim() : "";
    const hostname = (typeof payload.hostname === "string" ? payload.hostname.trim() : "") || hostId;
    if (!/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/.test(hostId) || !hostname || hostname.length > 128) {
      return jsonResponse({ error: "invalid_host" }, 400);
    }

    const code = generateSecret();
    const codeHash = await hashSecret(code);
    const expiresAt = Date.now() + 10 * 60 * 1000;
    this.ctx.storage.sql.exec(
      "DELETE FROM host_enrollments WHERE host_id = ? OR expires_at <= ?",
      hostId,
      Date.now()
    );
    this.ctx.storage.sql.exec(
      `INSERT INTO host_enrollments (code_hash, host_id, hostname, expires_at)
       VALUES (?, ?, ?, ?)`,
      codeHash,
      hostId,
      hostname,
      expiresAt
    );

    return jsonResponse({ code, hostId, hostname, expiresAt }, 201);
  }

  async handleCompleteEnrollment(request) {
    let payload;
    try {
      payload = await request.json();
    } catch {
      return jsonResponse({ error: "invalid_json" }, 400);
    }
    if (!payload || typeof payload !== "object" || Array.isArray(payload)) {
      return jsonResponse({ error: "invalid_json" }, 400);
    }

    const code = typeof payload.code === "string" ? payload.code.trim() : "";
    const hostname = typeof payload.hostname === "string" ? payload.hostname.trim() : "";
    const token = typeof payload.token === "string" ? payload.token.trim() : "";
    if (!code || !hostname || hostname.length > 128 || !/^[A-Za-z0-9_-]{43}$/.test(token)) {
      return jsonResponse({ error: "invalid_enrollment" }, 400);
    }

    const codeHash = await hashSecret(code);
    const tokenHash = await hashSecret(token);
    const createdAt = new Date().toISOString();
    const hostId = this.ctx.storage.transactionSync(() => {
      const enrollment = this.ctx.storage.sql
        .exec(
          `SELECT host_id, expires_at FROM host_enrollments
           WHERE code_hash = ?`,
          codeHash
        )
        .toArray()[0];
      if (!enrollment || enrollment.expires_at <= Date.now()) {
        return null;
      }

      this.ctx.storage.sql.exec("DELETE FROM host_enrollments WHERE code_hash = ?", codeHash);
      this.ctx.storage.sql.exec(
        `INSERT INTO host_credentials (host_id, hostname, token_hash, created_at, revoked_at)
         VALUES (?, ?, ?, ?, NULL)
         ON CONFLICT(host_id) DO UPDATE SET
           hostname = excluded.hostname,
           token_hash = excluded.token_hash,
           created_at = excluded.created_at,
           revoked_at = NULL`,
        enrollment.host_id,
        hostname,
        tokenHash,
        createdAt
      );
      return enrollment.host_id;
    });

    if (!hostId) {
      return jsonResponse({ error: "invalid_or_expired_enrollment" }, 401);
    }

    for (const socket of this.ctx.getWebSockets(hostId)) {
      try {
        socket.close(4001, "host_credential_rotated");
      } catch {}
    }

    return jsonResponse({ hostId, hostname, enrolledAt: createdAt });
  }

  async handleCreateWebSocketTicket(request) {
    let payload;
    try {
      payload = await request.json();
    } catch {
      return jsonResponse({ error: "invalid_json" }, 400);
    }
    if (!payload || typeof payload !== "object" || Array.isArray(payload)) {
      return jsonResponse({ error: "invalid_json" }, 400);
    }

    const controllerId = typeof payload.controllerId === "string" ? payload.controllerId.trim() : "";
    const hostId = typeof payload.hostId === "string" ? payload.hostId.trim() : "";
    if (!/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/.test(controllerId)
      || !/^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$/.test(hostId)) {
      return jsonResponse({ error: "invalid_controller_or_host_id" }, 400);
    }

    const ticket = generateSecret();
    const ticketHash = await hashSecret(ticket);
    const expiresAt = Date.now() + 60 * 1000;
    this.ctx.storage.sql.exec("DELETE FROM controller_ws_tickets WHERE expires_at <= ?", Date.now());
    this.ctx.storage.sql.exec(
      `INSERT INTO controller_ws_tickets (ticket_hash, controller_id, host_id, expires_at)
       VALUES (?, ?, ?, ?)`,
      ticketHash,
      controllerId,
      hostId,
      expiresAt
    );

    return jsonResponse({ ticket, expiresAt }, 201);
  }

  async consumeWebSocketTicket(ticket, controllerId, hostId) {
    if (!ticket || !controllerId || !hostId) {
      return false;
    }

    const ticketHash = await hashSecret(ticket);
    return this.ctx.storage.transactionSync(() => {
      const row = this.ctx.storage.sql
        .exec(
          `SELECT controller_id, host_id, expires_at FROM controller_ws_tickets
           WHERE ticket_hash = ?`,
          ticketHash
        )
        .toArray()[0];
      if (!row || row.controller_id !== controllerId || row.host_id !== hostId || row.expires_at <= Date.now()) {
        return false;
      }
      this.ctx.storage.sql.exec(
        "DELETE FROM controller_ws_tickets WHERE ticket_hash = ?",
        ticketHash
      );
      return true;
    });
  }

  async handleWebSocketUpgrade(request, url) {
    const peerId = (url.searchParams.get("id") || "").trim();
    if (!peerId) {
      return jsonResponse({ error: "missing_id_param" }, 400);
    }

    const rawRole = (url.searchParams.get("role") || "").trim().toLowerCase();
    if (rawRole !== "controller" && rawRole !== "host") {
      return jsonResponse({ error: "invalid_role" }, 400);
    }
    const role = rawRole;
    if ((request.headers.get("Upgrade") || "").toLowerCase() !== "websocket") {
      return jsonResponse({ error: "websocket_upgrade_required" }, 426);
    }

    const requestedHostId = (url.searchParams.get("host_id") || "").trim();
    const legacyControllerAuthorized = role === "controller"
      && isAuthorized(request, this.env.SIGNAL_CONTROLLER_AUTH_TOKEN);
    const ticketAuthorized = role === "controller"
      && await this.consumeWebSocketTicket(url.searchParams.get("ticket"), peerId, requestedHostId);
    const authorized = role === "controller"
      ? legacyControllerAuthorized || ticketAuthorized
      : await this.isHostAuthorized(request, peerId);
    if (!authorized) {
      return jsonResponse({ error: "unauthorized" }, 401);
    }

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
      allowedHostId: ticketAuthorized ? requestedHostId : "",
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

    if (meta.role === "controller" && meta.allowedHostId && payload.para !== meta.allowedHostId) {
      try {
        ws.send(JSON.stringify({
          de: "system",
          para: senderId,
          tipo: "error",
          dados: { code: "host_not_authorized", target: payload.para },
        }));
      } catch {}
      return;
    }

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
  const iceServers = await getICEServersOrdenados(env);
  return jsonResponse({ iceServers });
}

export default {
  async fetch(request, env) {
    const url = new URL(request.url);
    currentOrigin = request.headers.get("Origin") || "";

    if (request.method === "OPTIONS") {
      return new Response(null, { status: 204, headers: corsHeadersFor(currentOrigin) });
    }

    if (url.pathname === "/health") {
      return new Response("OK", { status: 200 });
    }

    if ((url.pathname === "/hosts" || url.pathname === "/audit" || url.pathname === "/managed-hosts") && request.method === "GET") {
      if (!isAuthorized(request, env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      const room = env.SIGNALING.get(env.SIGNALING.idFromName("default"));
      return room.fetch(request);
    }

    if (url.pathname.startsWith("/managed-hosts/") && request.method === "DELETE") {
      if (!isAuthorized(request, env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      const room = env.SIGNALING.get(env.SIGNALING.idFromName("default"));
      return room.fetch(request);
    }

    if (["/ice-servers", "/ws", "/enroll", "/ws-tickets"].includes(url.pathname)) {
      if ((url.pathname === "/ice-servers" || url.pathname === "/ws") && request.method !== "GET") {
        return jsonResponse({ error: "method_not_allowed" }, 405);
      }
      if ((url.pathname === "/enroll" || url.pathname === "/ws-tickets") && request.method !== "POST") {
        return jsonResponse({ error: "method_not_allowed" }, 405);
      }
      const room = env.SIGNALING.get(env.SIGNALING.idFromName("default"));
      return room.fetch(request);
    }

    if (url.pathname === "/enrollments") {
      if (request.method !== "POST") {
        return jsonResponse({ error: "method_not_allowed" }, 405);
      }
      if (!isAuthorized(request, env.SIGNAL_CONTROLLER_AUTH_TOKEN)) {
        return jsonResponse({ error: "unauthorized" }, 401);
      }
      const room = env.SIGNALING.get(env.SIGNALING.idFromName("default"));
      return room.fetch(request);
    }

    return jsonResponse({ error: "not_found" }, 404);
  },
};