import { DurableObject } from "cloudflare:workers";

const FALLBACK_STUN_SERVERS = [
  { urls: ["stun:stun.cloudflare.com:3478", "stun:stun.l.google.com:19302"] },
];

const CORS_HEADERS = {
  "Access-Control-Allow-Origin": "*",
  "Access-Control-Allow-Methods": "GET, OPTIONS",
  "Access-Control-Allow-Headers": "Authorization, Content-Type",
};

// SignalingRoom gerencia conexões WebSocket ativas usando a WebSocket Hibernation API,
// preservando o estado dos peers sem consumir tempo de CPU enquanto ociosos.
export class SignalingRoom extends DurableObject {
  async fetch(request) {
    if (request.headers.get("Upgrade") !== "websocket") {
      return new Response("Upgrade para WebSocket obrigatório", { status: 426 });
    }

    const url = new URL(request.url);
    const peerId = url.searchParams.get("id");
    if (!peerId) {
      return new Response("Parâmetro 'id' obrigatório na query string", { status: 400 });
    }

    // Encerra conexões anteriores com o mesmo ID para evitar sessões duplicadas.
    for (const existing of this.ctx.getWebSockets(peerId)) {
      try {
        existing.close(1000, "replaced_by_new_connection");
      } catch {}
    }

    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);

    // Aceita o WebSocket em modo hibernation e associa o peerId como tag de roteamento.
    this.ctx.acceptWebSocket(server, [peerId]);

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

    // Define o remetente a partir da tag da conexão para evitar falsificação de identidade.
    const tags = this.ctx.getTags(ws);
    payload.de = tags[0] || "";
    if (!payload.para) return;

    const targets = this.ctx.getWebSockets(payload.para);
    const serialized = JSON.stringify(payload);
    for (const target of targets) {
      try {
        target.send(serialized);
      } catch {}
    }
  }

  async webSocketClose(ws, code, reason) {
    try {
      ws.close(code, reason);
    } catch {}
  }
}

// Gera credenciais TURN efêmeras na API Cloudflare Realtime mantendo as chaves no servidor.
async function handleIceServers(request, env) {
  if (env.SIGNAL_AUTH_TOKEN) {
    const authHeader = request.headers.get("Authorization") || "";
    if (authHeader !== `Bearer ${env.SIGNAL_AUTH_TOKEN}`) {
      return new Response(JSON.stringify({ error: "unauthorized" }), {
        status: 401,
        headers: { ...CORS_HEADERS, "Content-Type": "application/json" },
      });
    }
  }

  if (!env.TURN_KEY_ID || !env.TURN_KEY_API_TOKEN) {
    return new Response(JSON.stringify({ iceServers: FALLBACK_STUN_SERVERS }), {
      status: 200,
      headers: { ...CORS_HEADERS, "Content-Type": "application/json" },
    });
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
    return new Response(JSON.stringify({ error: "turn_generation_failed" }), {
      status: 502,
      headers: { ...CORS_HEADERS, "Content-Type": "application/json" },
    });
  }

  const data = await cfResp.json();
  return new Response(JSON.stringify(data), {
    status: 200,
    headers: {
      ...CORS_HEADERS,
      "Content-Type": "application/json",
      "Cache-Control": "no-store",
    },
  });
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
      return handleIceServers(request, env);
    }

    if (url.pathname === "/ws") {
      const roomId = env.SIGNALING.idFromName("default");
      const room = env.SIGNALING.get(roomId);
      return room.fetch(request);
    }

    return new Response("Not Found", { status: 404 });
  },
};