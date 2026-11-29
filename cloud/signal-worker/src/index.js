import { DurableObject } from "cloudflare:workers";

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

    // Encerra conexões anteriores com o mesmo ID para evitar sessões duplicadas
    for (const existing of this.ctx.getWebSockets(peerId)) {
      try {
        existing.close(1000, "replaced_by_new_connection");
      } catch {}
    }

    const pair = new WebSocketPair();
    const [client, server] = Object.values(pair);

    // Aceita o WebSocket em modo hibernation e associa o peerId como tag de roteamento
    this.ctx.acceptWebSocket(server, [peerId]);

    return new Response(null, { status: 101, webSocket: client });
  }

  // Invocado pelo runtime quando um payload chega em um WebSocket hibernado
  async webSocketMessage(ws, message) {
    if (typeof message !== "string") return;

    let payload;
    try {
      payload = JSON.parse(message);
    } catch {
      return;
    }

    // Define o remetente a partir da tag da conexão para evitar falsificação de identidade
    const tags = this.ctx.getTags(ws);
    payload.de = tags[0] || "";
    if (!payload.para) return;

    // Encaminha mensagens de sinalização (SDP offer/answer e ICE candidates) ao peer destino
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

export default {
  async fetch(request, env) {
    const url = new URL(request.url);

    if (url.pathname === "/health") {
      return new Response("OK", { status: 200 });
    }

    if (url.pathname === "/ws") {
      const roomId = env.SIGNALING.idFromName("default");
      const room = env.SIGNALING.get(roomId);
      return room.fetch(request);
    }

    return new Response("Not Found", { status: 404 });
  },
};