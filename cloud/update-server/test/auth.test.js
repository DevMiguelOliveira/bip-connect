import assert from "node:assert/strict";
import test from "node:test";
import { createServer } from "node:http";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { writeFileSync, unlinkSync, existsSync } from "node:fs";
import { join } from "node:path";

const PORT = 8798;
const BASE = `http://127.0.0.1:${PORT}`;
const SERVER_DIR = "D:/Projetos/Bip-connect/cloud/update-server";

let serverProc;

async function aguardarServidor(tentativas = 50) {
  for (let i = 0; i < tentativas; i++) {
    try {
      const resp = await fetch(`${BASE}/health`);
      if (resp.ok) return;
    } catch {
      // ainda não subiu
    }
    await new Promise((r) => setTimeout(r, 200));
  }
  throw new Error("Servidor de update não iniciou a tempo");
}

async function json(path, headers = {}) {
  const opts = { headers: { "Content-Type": "application/json", ...headers } };
  const resp = await fetch(`${BASE}${path}`, opts);
  const text = await resp.text();
  return { status: resp.status, body: text ? JSON.parse(text) : {} };
}

test("download de binário exige autenticação quando UPDATE_AUTH_TOKEN está configurado", async () => {
  // Inicia o servidor com token configurado.
  serverProc = spawn("node", ["server.js"], {
    cwd: SERVER_DIR,
    env: {
      ...process.env,
      PORT: String(PORT),
      UPDATE_AUTH_TOKEN: "token-secreto-e2e",
    },
    stdio: ["ignore", "pipe", "pipe"],
  });

  serverProc.stdout.on("data", () => {});
  serverProc.stderr.on("data", () => {});

  try {
    await aguardarServidor();

    // 1. Download SEM token deve retornar 401.
    const semToken = await json("/downloads/bip-host-1.0.1.exe");
    assert.equal(
      semToken.status,
      401,
      "download sem token deve retornar 401"
    );
    assert.equal(semToken.body.error, "unauthorized");

    // 2. Download COM token correto deve retornar 200 (ou 404 se o arquivo não existe localmente,
    // mas nunca 401). Como não há .exe na pasta de downloads, esperamos 404 e não 401.
    const comToken = await json("/downloads/bip-host-1.0.1.exe", {
      Authorization: "Bearer token-secreto-e2e",
    });
    assert.notEqual(
      comToken.status,
      401,
      "download com token correto não deve retornar 401"
    );

    // 3. Download com token ERRADO deve retornar 401.
    const tokenErrado = await json("/downloads/bip-host-1.0.1.exe", {
      Authorization: "Bearer token-errado",
    });
    assert.equal(
      tokenErrado.status,
      401,
      "download com token errado deve retornar 401"
    );

    // 4. Manifesto continua público (não exige token).
    const manifesto = await json("/manifest/host.json");
    assert.equal(
      manifesto.status,
      200,
      "manifesto deve continuar público sem token"
    );
  } finally {
    if (serverProc) {
      serverProc.kill("SIGINT");
      await once(serverProc, "exit").catch(() => {});
    }
  }
});

test("sem UPDATE_AUTH_TOKEN, downloads não exigem autenticação (compatibilidade)", async () => {
  serverProc = spawn("node", ["server.js"], {
    cwd: SERVER_DIR,
    env: { ...process.env, PORT: String(PORT) },
    stdio: ["ignore", "pipe", "pipe"],
  });

  serverProc.stdout.on("data", () => {});
  serverProc.stderr.on("data", () => {});

  try {
    await aguardarServidor();

    const resp = await json("/downloads/bip-host-1.0.1.exe");
    // Sem token configurado, não há 401 (pode ser 404 se arquivo não existe localmente).
    assert.notEqual(
      resp.status,
      401,
      "sem UPDATE_AUTH_TOKEN, download não deve exigir autenticação"
    );
  } finally {
    if (serverProc) {
      serverProc.kill("SIGINT");
      await once(serverProc, "exit").catch(() => {});
    }
  }
});
