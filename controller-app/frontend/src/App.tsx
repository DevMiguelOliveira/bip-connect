import { useCallback, useEffect, useMemo, useState } from "react";
import { AdminService } from "../bindings/changeme";
import type { AuditLog, HostInfo } from "../bindings/changeme/models";

type ActiveTab = "hosts" | "audit";

export default function App() {
  const [activeTab, setActiveTab] = useState<ActiveTab>("hosts");
  const [hosts, setHosts] = useState<HostInfo[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
  const [search, setSearch] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [hasToken, setHasToken] = useState(true);
  const [tokenInput, setTokenInput] = useState("");
  const [lastUpdated, setLastUpdated] = useState<string>("");

  const refreshData = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const cfg = await AdminService.GetConfig();
      setHasToken(cfg.hasToken);
      if (!cfg.hasToken) {
        setLoading(false);
        return;
      }

      const [hostList, logList] = await Promise.all([
        AdminService.ListHosts(),
        AdminService.ListAuditLogs(),
      ]);
      setHosts(hostList ?? []);
      setAuditLogs(logList ?? []);
      setLastUpdated(new Date().toLocaleTimeString("pt-BR"));
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    refreshData();
    const timer = setInterval(refreshData, 10000);
    return () => clearInterval(timer);
  }, [refreshData]);

  const handleSaveToken = async () => {
    if (!tokenInput.trim()) return;
    await AdminService.SetAuthToken(tokenInput.trim());
    setTokenInput("");
    await refreshData();
  };

  // Filtra lojas por ID ou hostname para escalar com fluidez em 1.000+ endpoints.
  const filteredHosts = useMemo(() => {
    const q = search.trim().toLowerCase();
    if (!q) return hosts;
    return hosts.filter(
      (h) =>
        h.id.toLowerCase().includes(q) ||
        (h.hostname && h.hostname.toLowerCase().includes(q))
    );
  }, [hosts, search]);

  return (
    <div
      style={{
        minHeight: "100vh",
        backgroundColor: "#0f172a",
        color: "#f8fafc",
        fontFamily: "system-ui, -apple-system, sans-serif",
        display: "flex",
        flexDirection: "column",
      }}
    >
      {/* Cabeçalho principal */}
      <header
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          padding: "14px 24px",
          backgroundColor: "#1e293b",
          borderBottom: "1px solid #334155",
        }}
      >
        <div style={{ display: "flex", alignItems: "center", gap: 16 }}>
          <strong style={{ fontSize: 18, letterSpacing: "-0.02em" }}>
            Bip Connect Admin
          </strong>
          <nav style={{ display: "flex", gap: 8 }}>
            <button
              onClick={() => setActiveTab("hosts")}
              style={navButtonStyle(activeTab === "hosts")}
            >
              Lojas Online ({hosts.length})
            </button>
            <button
              onClick={() => setActiveTab("audit")}
              style={navButtonStyle(activeTab === "audit")}
            >
              Auditoria ({auditLogs.length})
            </button>
          </nav>
        </div>

        <div style={{ display: "flex", alignItems: "center", gap: 12 }}>
          {lastUpdated && (
            <span style={{ fontSize: 12, color: "#94a3b8" }}>
              Atualizado às {lastUpdated}
            </span>
          )}
          <button
            onClick={refreshData}
            disabled={loading}
            style={{
              padding: "6px 14px",
              borderRadius: 6,
              border: "1px solid #475569",
              backgroundColor: "#0f172a",
              color: "#f8fafc",
              cursor: "pointer",
              fontSize: 13,
            }}
          >
            {loading ? "Atualizando..." : "Atualizar"}
          </button>
        </div>
      </header>

      {/* Conteúdo */}
      <main style={{ padding: 24, flex: 1 }}>
        {!hasToken && (
          <div
            style={{
              backgroundColor: "#1e293b",
              border: "1px solid #f59e0b",
              borderRadius: 8,
              padding: 16,
              marginBottom: 20,
              display: "flex",
              alignItems: "center",
              gap: 12,
            }}
          >
            <span style={{ fontSize: 14, color: "#fcd34d" }}>
              Variável BIP_AUTH_TOKEN não detectada. Informe o token da sessão:
            </span>
            <input
              type="password"
              value={tokenInput}
              onChange={(e) => setTokenInput(e.target.value)}
              placeholder="Cole o SIGNAL_AUTH_TOKEN"
              style={{
                flex: 1,
                maxWidth: 360,
                padding: "6px 10px",
                borderRadius: 6,
                border: "1px solid #475569",
                backgroundColor: "#0f172a",
                color: "#fff",
              }}
            />
            <button onClick={handleSaveToken} style={primaryButtonStyle}>
              Autenticar
            </button>
          </div>
        )}

        {error && (
          <div
            style={{
              backgroundColor: "#450a0a",
              border: "1px solid #dc2626",
              color: "#fecaca",
              padding: "10px 14px",
              borderRadius: 8,
              marginBottom: 16,
              fontSize: 13,
            }}
          >
            {error}
          </div>
        )}

        {activeTab === "hosts" ? (
          <section>
            <div
              style={{
                display: "flex",
                justifyContent: "space-between",
                alignItems: "center",
                marginBottom: 16,
              }}
            >
              <input
                type="text"
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Filtrar por ID da loja ou hostname..."
                style={{
                  width: 340,
                  padding: "8px 12px",
                  borderRadius: 6,
                  border: "1px solid #334155",
                  backgroundColor: "#1e293b",
                  color: "#f8fafc",
                  fontSize: 14,
                }}
              />
              <span style={{ fontSize: 13, color: "#94a3b8" }}>
                Exibindo {filteredHosts.length} de {hosts.length} endpoints online
              </span>
            </div>

            <div style={tableContainerStyle}>
              <table style={tableStyle}>
                <thead>
                  <tr style={{ backgroundColor: "#1e293b", textAlign: "left" }}>
                    <th style={thStyle}>ID da Loja</th>
                    <th style={thStyle}>Hostname</th>
                    <th style={thStyle}>Conectado desde</th>
                    <th style={thStyle}>Status</th>
                    <th style={thStyle}>Ação</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredHosts.length === 0 ? (
                    <tr>
                      <td
                        colSpan={5}
                        style={{ padding: 24, textAlign: "center", color: "#64748b" }}
                      >
                        Nenhum Bip Connect Host online encontrado.
                      </td>
                    </tr>
                  ) : (
                    filteredHosts.map((host) => (
                      <tr key={host.id} style={{ borderTop: "1px solid #1e293b" }}>
                        <td style={tdStyle}>
                          <strong>{host.id}</strong>
                        </td>
                        <td style={tdStyle}>{host.hostname || "—"}</td>
                        <td style={tdStyle}>
                          {host.connectedAt
                            ? new Date(host.connectedAt).toLocaleString("pt-BR")
                            : "—"}
                        </td>
                        <td style={tdStyle}>
                          <span
                            style={{
                              padding: "2px 8px",
                              borderRadius: 999,
                              fontSize: 12,
                              backgroundColor: "#14532d",
                              color: "#86efac",
                            }}
                          >
                            {host.status || "online"}
                          </span>
                        </td>
                        <td style={tdStyle}>
                          <button
                            onClick={() =>
                              alert(`Sessão WebRTC para ${host.id} entra no Marco 3B.2`)
                            }
                            style={primaryButtonStyle}
                          >
                            Conectar
                          </button>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </section>
        ) : (
          <section>
            <div style={tableContainerStyle}>
              <table style={tableStyle}>
                <thead>
                  <tr style={{ backgroundColor: "#1e293b", textAlign: "left" }}>
                    <th style={thStyle}>Sessão</th>
                    <th style={thStyle}>Técnico</th>
                    <th style={thStyle}>Loja (Host)</th>
                    <th style={thStyle}>Início</th>
                    <th style={thStyle}>Término</th>
                  </tr>
                </thead>
                <tbody>
                  {auditLogs.length === 0 ? (
                    <tr>
                      <td
                        colSpan={5}
                        style={{ padding: 24, textAlign: "center", color: "#64748b" }}
                      >
                        Nenhum registro de auditoria encontrado.
                      </td>
                    </tr>
                  ) : (
                    auditLogs.map((log) => (
                      <tr
                        key={log.session_id}
                        style={{ borderTop: "1px solid #1e293b" }}
                      >
                        <td style={tdStyle}>{log.session_id}</td>
                        <td style={tdStyle}>{log.controller_id}</td>
                        <td style={tdStyle}>
                          <strong>{log.host_id}</strong>
                        </td>
                        <td style={tdStyle}>
                          {log.started_at
                            ? new Date(log.started_at).toLocaleString("pt-BR")
                            : "—"}
                        </td>
                        <td style={tdStyle}>
                          {log.ended_at
                            ? new Date(log.ended_at).toLocaleString("pt-BR")
                            : "Em andamento"}
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </section>
        )}
      </main>
    </div>
  );
}

function navButtonStyle(active: boolean): React.CSSProperties {
  return {
    padding: "6px 14px",
    borderRadius: 6,
    border: "none",
    backgroundColor: active ? "#2563eb" : "transparent",
    color: active ? "#ffffff" : "#94a3b8",
    fontWeight: 600,
    cursor: "pointer",
    fontSize: 13,
  };
}

const primaryButtonStyle: React.CSSProperties = {
  padding: "6px 14px",
  borderRadius: 6,
  border: "none",
  backgroundColor: "#2563eb",
  color: "#ffffff",
  fontWeight: 600,
  cursor: "pointer",
  fontSize: 13,
};

const tableContainerStyle: React.CSSProperties = {
  border: "1px solid #1e293b",
  borderRadius: 8,
  overflow: "hidden",
  backgroundColor: "#0b1120",
};

const tableStyle: React.CSSProperties = {
  width: "100%",
  borderCollapse: "collapse",
  fontSize: 14,
};

const thStyle: React.CSSProperties = {
  padding: "12px 16px",
  fontSize: 12,
  textTransform: "uppercase",
  color: "#94a3b8",
  letterSpacing: "0.04em",
};

const tdStyle: React.CSSProperties = {
  padding: "12px 16px",
  color: "#e2e8f0",
};