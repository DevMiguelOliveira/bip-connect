import { createServer } from "node:http";
import { existsSync, readFileSync, statSync, createReadStream } from "node:fs";
import { join, parse, sep } from "node:path";
import { fileURLToPath } from "node:url";

const __dirname = fileURLToPath(new URL(".", import.meta.url));

// Diretório que contém os arquivos de manifesto JSON (padrão: installer/manifests do monorepo).
const MANIFEST_DIR = process.env.UPDATE_MANIFEST_DIR
  ? process.env.UPDATE_MANIFEST_DIR
  : join(__dirname, "..", "..", "installer", "manifests");

// Diretório que contém os binários disponíveis para download (padrão: ./downloads).
const DOWNLOAD_DIR = process.env.UPDATE_DOWNLOAD_DIR
  ? process.env.UPDATE_DOWNLOAD_DIR
  : join(__dirname, "downloads");

const PORT = Number(process.env.PORT || 8787);

// Arquivos de manifesto permitidos (nomes exatos, sem travessia de diretório).
const ALLOWED_MANIFESTS = new Set(["host.json", "admin.json"]);

// CORS para permitir que clientes de qualquer origem consultem o manifesto.
const CORS_HEADERS = {
  "Access-Control-Allow-Origin": "*",
  "Access-Control-Allow-Methods": "GET, OPTIONS",
  "Access-Control-Allow-Headers": "Accept, User-Agent",
};

function json(body, status = 200, extraHeaders = {}) {
  const payload = typeof body === "string" ? body : JSON.stringify(body);
  return new Response(payload, {
    status,
    headers: {
      "Content-Type": "application/json; charset=utf-8",
      "Cache-Control": "no-store",
      ...CORS_HEADERS,
      ...extraHeaders,
    },
  });
}

// Sanitiza o nome do arquivo para impedir travessia de diretório (../).
function safeName(name) {
  const parsed = parse(name);
  return parsed.base === name && !name.includes(sep) && !name.includes("/");
}

function handleRequest(req, res) {
  const url = new URL(req.url, `http://${req.headers.host}`);
  const { pathname, searchParams } = url;

  if (req.method === "OPTIONS") {
    res.writeHead(204, CORS_HEADERS);
    res.end();
    return;
  }

  if (req.method !== "GET") {
    res.writeHead(405, { ...CORS_HEADERS, "Content-Type": "application/json" });
    res.end(JSON.stringify({ error: "method_not_allowed" }));
    return;
  }

  // 1. Manifesto de atualização: /manifest/<host|admin>.json
  if (pathname.startsWith("/manifest/")) {
    const fileName = pathname.slice("/manifest/".length);
    if (!safeName(fileName) || !ALLOWED_MANIFESTS.has(fileName)) {
      res.writeHead(404, { ...CORS_HEADERS, "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: "manifest_not_found" }));
      return;
    }
    const filePath = join(MANIFEST_DIR, fileName);
    if (!existsSync(filePath)) {
      res.writeHead(404, { ...CORS_HEADERS, "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: "manifest_not_found" }));
      return;
    }
    try {
      const content = readFileSync(filePath, "utf8");
      // Valida que é JSON válido antes de servir.
      JSON.parse(content);
      res.writeHead(200, {
        ...CORS_HEADERS,
        "Content-Type": "application/json; charset=utf-8",
        "Cache-Control": "no-store",
      });
      res.end(content);
    } catch (err) {
      res.writeHead(500, { ...CORS_HEADERS, "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: "manifest_invalid" }));
    }
    return;
  }

  // 2. Download de binário: /downloads/<arquivo>.exe
  if (pathname.startsWith("/downloads/")) {
    const fileName = pathname.slice("/downloads/".length);
    if (!safeName(fileName)) {
      res.writeHead(400, { ...CORS_HEADERS, "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: "invalid_file_name" }));
      return;
    }
    const filePath = join(DOWNLOAD_DIR, fileName);
    if (!existsSync(filePath)) {
      res.writeHead(404, { ...CORS_HEADERS, "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: "file_not_found" }));
      return;
    }
    try {
      const stat = statSync(filePath);
      if (!stat.isFile()) {
        res.writeHead(400, { ...CORS_HEADERS, "Content-Type": "application/json" });
        res.end(JSON.stringify({ error: "not_a_file" }));
        return;
      }
      res.writeHead(200, {
        ...CORS_HEADERS,
        "Content-Type": "application/octet-stream",
        "Content-Length": String(stat.size),
        "Accept-Ranges": "bytes",
        "Cache-Control": "public, max-age=31536000, immutable",
      });
      createReadStream(filePath).pipe(res);
    } catch (err) {
      res.writeHead(500, { ...CORS_HEADERS, "Content-Type": "application/json" });
      res.end(JSON.stringify({ error: "read_error" }));
    }
    return;
  }

  // 3. Health check
  if (pathname === "/health") {
    res.writeHead(200, { ...CORS_HEADERS, "Content-Type": "application/json" });
    res.end(JSON.stringify({ status: "ok", service: "Bip Connect Update Server" }));
    return;
  }

  res.writeHead(404, { ...CORS_HEADERS, "Content-Type": "application/json" });
  res.end(JSON.stringify({ error: "not_found" }));
}

const server = createServer(handleRequest);

server.listen(PORT, () => {
  // eslint-disable-next-line no-console
  console.log(`Update server ouvindo em http://127.0.0.1:${PORT}`);
  console.log(`Manifestos: ${MANIFEST_DIR}`);
  console.log(`Downloads:  ${DOWNLOAD_DIR}`);
});

export default server;
