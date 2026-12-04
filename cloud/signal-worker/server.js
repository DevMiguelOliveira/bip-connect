#!/usr/bin/env node
/**
 * Bip Connect Signal Worker - Versão Local para Termux
 *
 * Servidor de sinalização WebRTC que roda localmente no Redmi Note 11 via Termux.
 * Substitui o Cloudflare Workers para desenvolvimento/homologação.
 *
 * Endpoints:
 *   GET  /                          - Status
 *   GET  /ice-servers               - Retorna servidores STUN/TURN
 *   POST /enroll                    - Registra um host
 *   POST /ws-tickets                - Gera ticket para conexão WebSocket
 *   WS   /ws?id=&role=&host_id=     - WebSocket de sinalização
 */

import { createServer } from "http";
import { WebSocketServer } from "ws";
import { parse } from "url";

const PORT = process.env.PORT || 8080;
const HOST = "0.0.0.0";

// Clientes conectados via WebSocket
const clients = new Map(); // id -> { ws, role, hostId }

// Gerar credenciais TURN efêmeras (simplificado para Termux local)
// Em produção, use credenciais reais do Twilio, Xirsys, ou coturn próprio
const FALLBACK_STUN = [
  { urls: "stun:stun.cloudflare.com:3478" },
  { urls: "stun:stun.l.google.com:19302" },
];

// Configurações TURN opcionais (configure se tiver um coturn rodando)
// const TURN_CONFIG = {
//   urls: "turn:SEU_IP:3478",
//   username: "turnuser",
//   credential: "turnsenha123",
// };

function getICEServers() {
  const servers = [...FALLBACK_STUN];
  // Se tiver TURN configurado, adiciona aqui
  // servers.push(TURN_CONFIG);
  return servers;
}

function generateTicket() {
  return Math.random().toString(36).substring(2, 15) +
         Date.now().toString(36);
}

const server = createServer((req, res) => {
  const { pathname } = parse(req.url, true);

  // CORS
  res.setHeader("Access-Control-Allow-Origin", "*");
  res.setHeader("Access-Control-Allow-Methods", "GET, POST, OPTIONS");
  res.setHeader("Access-Control-Allow-Headers", "Content-Type, Authorization");

  if (req.method === "OPTIONS") {
    res.writeHead(204);
    res.end();
    return;
  }

  // GET / - Status
  if (pathname === "/" && req.method === "GET") {
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({
      status: "ok",
      service: "Bip Connect Signal Worker",
      version: "1.0.0",
      clients: clients.size,
      timestamp: new Date().toISOString(),
    }));
    return;
  }

  // GET /ice-servers
  if (pathname === "/ice-servers" && req.method === "GET") {
    const hostId = parse(req.url, true).query.host_id;
    res.writeHead(200, { "Content-Type": "application/json" });
    res.end(JSON.stringify({
      iceServers: getICEServers(),
      hostId: hostId || null,
    }));
    return;
  }

  // POST /enroll
  if (pathname === "/enroll" && req.method === "POST") {
    let body = "";
    req.on("data", chunk => body += chunk);
    req.on("end", () => {
      try {
        const data = JSON.parse(body);
        const hostId = "host-" + Math.random().toString(36).substring(7);
        res.writeHead(200, { "Content-Type": "application/json" });
        res.end(JSON.stringify({
          hostId,
          token: generateTicket(),
          message: "Host registrado com sucesso",
        }));
      } catch (e) {
        res.writeHead(400, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ error: "Dados inválidos" }));
      }
    });
    return;
  }

  // POST /ws-tickets
  if (pathname === "/ws-tickets" && req.method === "POST") {
    let body = "";
    req.on("data", chunk => body += chunk);
    req.on("end", () => {
      try {
        const data = JSON.parse(body);
        const ticket = generateTicket();
        res.writeHead(201, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ ticket }));
      } catch (e) {
        res.writeHead(400, { "Content-Type": "application/json" });
        res.end(JSON.stringify({ error: "Dados inválidos" }));
      }
    });
    return;
  }

  res.writeHead(404, { "Content-Type": "text/plain" });
  res.end("Not found");
});

// WebSocket de sinalização
const wss = new WebSocketServer({ server, path: "/ws" });

wss.on("connection", (ws, req) => {
  const { id, role, host_id, ticket } = parse(req.url, true).query;
  const clientId = id || Math.random().toString(36).substring(7);

  clients.set(clientId, { ws, role, hostId: host_id });

  console.log(`[${new Date().toISOString()}] WS conectado: ${clientId} (role=${role}, host=${host_id})`);

  ws.on("message", (raw) => {
    try {
      const msg = JSON.parse(raw.toString());
      console.log(`[WS] ${clientId} -> ${msg.tipo} para ${msg.para || "broadcast"}`);

      // Repassar mensagem para o cliente destino
      if (msg.para && clients.has(msg.para)) {
        const target = clients.get(msg.para);
        if (target.ws.readyState === 1) { // WebSocket.OPEN
          target.ws.send(JSON.stringify({
            de: clientId,
            ...msg,
          }));
        }
      }

      // Se for offer/answer/ice, repassar de volta para o remetente (echo para teste local)
      // Em produção real, o remetente já recebe via o próprio destino
    } catch (e) {
      console.error(`[WS] Erro ao processar mensagem de ${clientId}:`, e.message);
    }
  });

  ws.on("close", () => {
    console.log(`[${new Date().toISOString()}] WS desconectado: ${clientId}`);
    clients.delete(clientId);
  });

  ws.on("error", (err) => {
    console.error(`[WS] Erro no cliente ${clientId}:`, err.message);
    clients.delete(clientId);
  });
});

server.listen(PORT, HOST, () => {
  console.log(`
========================================
  Bip Connect Signal Worker (Termux)
========================================
  HTTP:    http://${HOST}:${PORT}
  WS:      ws://${HOST}:${PORT}/ws
  ICE:     http://${HOST}:${PORT}/ice-servers
  Status:  http://${HOST}:${PORT}/
  Clientes: ${clients.size}
========================================
  Configure no host:   --signal ws://SEU_IP:${PORT}/ws
  Configure no admin:  mesma URL acima
  Em produção:         use HTTPS e domínios válidos
========================================
  `);
});

process.on("SIGINT", () => {
  console.log("\nEncerrando Signal Worker...");
  wss.close();
  server.close();
  process.exit(0);
});
