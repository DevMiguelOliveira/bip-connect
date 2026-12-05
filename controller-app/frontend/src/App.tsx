import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { AdminService } from "../bindings/github.com/DevMiguelOliveira/bip-connect/controller-app";
import type { AuditLog, HostInfo, ManagedHost } from "../bindings/github.com/DevMiguelOliveira/bip-connect/controller-app/models";
import Login from "./components/Login";
import RemoteSessionTab from "./components/RemoteSessionTab";
import Usuarios from "./components/Usuarios";
import Perfil from "./components/Perfil";
import Configuracoes from "./components/Configuracoes";

type ActiveTab = "hosts" | "audit" | "usuarios" | "perfil" | "settings" | `session:${string}`;

export default function App() {
  const [activeTab, setActiveTab] = useState<ActiveTab>("hosts");
  const [openSessions, setOpenSessions] = useState<HostInfo[]>([]);
  const [hosts, setHosts] = useState<HostInfo[]>([]);
  const [managedHosts, setManagedHosts] = useState<ManagedHost[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditLog[]>([]);
  const [search, setSearch] = useState("");
  const [loading, setLoading] = useState(true);
  const [refreshing, setRefreshing] = useState(false);
  const [hasLoaded, setHasLoaded] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [hasToken, setHasToken] = useState(true);
  const [tokenInput, setTokenInput] = useState("");
  const [theme, setTheme] = useState<"light" | "dark">("dark");
  const [lastUpdated, setLastUpdated] = useState<string>("");
  const [showEnrollment, setShowEnrollment] = useState(false);
  const [enrollmentHostId, setEnrollmentHostId] = useState("");
  const [enrollmentHostname, setEnrollmentHostname] = useState("");
  const [creatingEnrollment, setCreatingEnrollment] = useState(false);
  const [enrollmentCode, setEnrollmentCode] = useState("");
  const [enrollmentExpiresAt, setEnrollmentExpiresAt] = useState("");
  const [enrollmentError, setEnrollmentError] = useState<string | null>(null);
  const [codeCopied, setCodeCopied] = useState(false);
  const [pendingRevocation, setPendingRevocation] = useState<ManagedHost | null>(null);
  const [revokingHostId, setRevokingHostId] = useState<string | null>(null);
  const revokeDialogRef = useRef<HTMLDialogElement | null>(null);
  const refreshInFlightRef = useRef(false);
  const [isAuthenticated, setIsAuthenticated] = useState(false);
const savedUsuario = localStorage.getItem("bip-usuario-logado");
const [usuarioLogado, setUsuarioLogado] = useState<{ nome: string; role: string; login: string; permissoes: string[] } | null>(
  savedUsuario ? JSON.parse(savedUsuario) : null
);

  const handleOpenSession = (host: HostInfo) => {
    setOpenSessions((prev) =>
      prev.some((s) => s.id === host.id) ? prev : [...prev, host]
    );
    setActiveTab(`session:${host.id}`);
  };

  const handleCloseSession = (hostId: string) => {
    setOpenSessions((prev) => prev.filter((s) => s.id !== hostId));
    setActiveTab((curr) => (curr === `session:${hostId}` ? "hosts" : curr));
  };

  const handleLogout = () => {
    localStorage.removeItem("bip-auth-token");
    localStorage.removeItem("bip-usuario-logado");
    setUsuarioLogado(null);
    setIsAuthenticated(false);
    setActiveTab("hosts");
  };

  const refreshData = useCallback(async (silent = false) => {
    if (refreshInFlightRef.current) return;
    refreshInFlightRef.current = true;
    if (!silent) {
      setLoading(true);
      setError(null);
    }
    setRefreshing(true);
    try {
      const cfg = await AdminService.GetConfig();
      setHasToken(cfg.hasToken);
      if (!cfg.hasToken) {
        setHosts([]);
        setAuditLogs([]);
        setManagedHosts([]);
        setLastUpdated("");
        return;
      }

      const [hostList, logList, managedHostList] = await Promise.all([
        AdminService.ListHosts(),
        AdminService.ListAuditLogs(),
        AdminService.ListManagedHosts(),
      ]);
      setHosts(hostList ?? []);
      setAuditLogs(logList ?? []);
      setManagedHosts(managedHostList ?? []);
      setLastUpdated(new Date().toLocaleTimeString("pt-BR"));
      setError(null);
    } catch (err) {
      const message = err instanceof Error ? err.message : String(err);
      setError(message);
      if (message.includes("HTTP 401")) {
        setHasToken(false);
      }
    } finally {
      setLoading(false);
      setRefreshing(false);
      setHasLoaded(true);
      refreshInFlightRef.current = false;
    }
  }, []);

  useEffect(() => {
    refreshData();
    const timer = setInterval(() => refreshData(true), 10000);
    return () => clearInterval(timer);
  }, [refreshData]);

  useEffect(() => {
    const saved = localStorage.getItem("bip-theme") as "light" | "dark" | null;
    if (saved) {
      setTheme(saved);
    }
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", theme);
    localStorage.setItem("bip-theme", theme);
  }, [theme]);

  useEffect(() => {
    const token = localStorage.getItem("bip-auth-token");
    if (token) {
      setIsAuthenticated(true);
    }
  }, []);

  useEffect(() => {
    const dialog = revokeDialogRef.current;
    if (!dialog) return;
    if (pendingRevocation && !dialog.open) dialog.showModal();
    if (!pendingRevocation && dialog.open) dialog.close();
  }, [pendingRevocation]);

  const handleSaveToken = async () => {
    if (!tokenInput.trim()) return;
    setError(null);
    try {
      await AdminService.SetAuthToken(tokenInput.trim());
      setTokenInput("");
      await refreshData();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    }
  };

  const handleCreateEnrollment = async () => {
    setEnrollmentError(null);
    setEnrollmentCode("");
    setCodeCopied(false);
    if (!enrollmentHostId.trim()) {
      setEnrollmentError("Informe um ID único para o host.");
      return;
    }

    setCreatingEnrollment(true);
    try {
      const enrollment = await AdminService.CreateHostEnrollment(
        enrollmentHostId.trim(),
        enrollmentHostname.trim()
      );
      setEnrollmentCode(enrollment.code);
      setEnrollmentExpiresAt(
        new Date(enrollment.expiresAt).toLocaleTimeString("pt-BR")
      );
    } catch (err) {
      setEnrollmentError(err instanceof Error ? err.message : String(err));
    } finally {
      setCreatingEnrollment(false);
    }
  };

  const handleCopyEnrollmentCode = async () => {
    if (!enrollmentCode) return;
    try {
      await navigator.clipboard.writeText(enrollmentCode);
      setCodeCopied(true);
    } catch {
      setCodeCopied(false);
      setEnrollmentError("Não foi possível copiar. Selecione e copie o código manualmente.");
    }
  };

  const requestHostRevocation = (host: ManagedHost) => {
    if (host.status === "revoked" || !hasToken) return;
    setPendingRevocation(host);
  };

  const confirmHostRevocation = async () => {
    if (!pendingRevocation) return;
    setRevokingHostId(pendingRevocation.id);
    try {
      await AdminService.RevokeHost(pendingRevocation.id);
      setPendingRevocation(null);
      await refreshData();
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setRevokingHostId(null);
    }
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

  const isSessionActive = activeTab.startsWith("session:");
  const canManageHosts = hasLoaded && hasToken && !error;
  const syncStatus = loading && !hasLoaded
    ? "Carregando dados"
    : refreshing
      ? "Sincronizando"
      : error
        ? "Falha na sincronização"
        : hasToken
          ? lastUpdated ? `Atualizado ${lastUpdated}` : "Pronto"
          : "Autenticação pendente";
  const visibleCount = (count: number) => hasLoaded && hasToken && !error ? count : "—";

  if (!isAuthenticated) {
    return (
      <div className="admin-app">
        <Login
          mode="login"
          onAuthenticated={(nome, role, login, permissoes) => {
            localStorage.setItem("bip-auth-token", "logado");
            const usuario = { nome, role, login, permissoes };
            localStorage.setItem("bip-usuario-logado", JSON.stringify(usuario));
            setUsuarioLogado(usuario);
            setIsAuthenticated(true);
          }}
        />
      </div>
    );
  }

  return (
    <div className="admin-app">
      <header className="topbar">
        <div className="topbar__inner">
          <div className="brand">
            <span className="brand__mark" aria-hidden="true">B</span>
            <span className="brand__copy">
              <strong>Bip Connect</strong>
              <small>Central de suporte</small>
            </span>
          </div>

          <nav className="primary-nav" aria-label="Navegação principal">
            <button
              className={`nav-item${activeTab === "hosts" ? " nav-item--active" : ""}`}
              onClick={() => setActiveTab("hosts")}
              aria-current={activeTab === "hosts" ? "page" : undefined}
            >
              <span className="nav-item__icon" aria-hidden="true">◫</span>
              Hosts <span className="nav-item__count">{visibleCount(hosts.length)}</span>
            </button>
            <button
              className={`nav-item${activeTab === "audit" ? " nav-item--active" : ""}`}
              onClick={() => setActiveTab("audit")}
              aria-current={activeTab === "audit" ? "page" : undefined}
            >
              <span className="nav-item__icon" aria-hidden="true">≡</span>
              Auditoria
            </button>
            <button
              className={`nav-item${activeTab === "usuarios" ? " nav-item--active" : ""}`}
              onClick={() => setActiveTab("usuarios")}
              aria-current={activeTab === "usuarios" ? "page" : undefined}
            >
              <span className="nav-item__icon" aria-hidden="true">👤</span>
              Usuários
            </button>
            <button
              className={`nav-item${activeTab === "perfil" ? " nav-item--active" : ""}`}
              onClick={() => setActiveTab("perfil")}
              aria-current={activeTab === "perfil" ? "page" : undefined}
            >
              <span className="nav-item__icon" aria-hidden="true">🙋</span>
              Perfil
            </button>
            <button
              className={`nav-item${activeTab === "settings" ? " nav-item--active" : ""}`}
              onClick={() => setActiveTab("settings")}
              aria-current={activeTab === "settings" ? "page" : undefined}
            >
              <span className="nav-item__icon" aria-hidden="true">⚙️</span>
              Configurações
            </button>
            {openSessions.map((session) => {
              const tabKey: ActiveTab = `session:${session.id}`;
              return (
                <button
                  key={session.id}
                  className={`nav-item${activeTab === tabKey ? " nav-item--active" : ""}`}
                  onClick={() => setActiveTab(tabKey)}
                  aria-current={activeTab === tabKey ? "page" : undefined}
                  title={`Sessão remota: ${session.id}`}
                >
                  <span className="nav-item__icon" aria-hidden="true">↗</span>
                  {session.id}
                </button>
              );
            })}
          </nav>

          <div className="topbar__actions">
            <span className="sync-status">
              <span className={`status-dot${refreshing ? " status-dot--busy" : ""}${error ? " status-dot--error" : ""}`} />
              <span aria-live="polite">{syncStatus}</span>
            </span>
            <button className="button button--secondary button--compact" onClick={() => refreshData()} disabled={refreshing}>
              <span aria-hidden="true">↻</span>
              Atualizar
            </button>
            <button
              className="button button--secondary button--compact theme-toggle"
              onClick={() => setTheme((prev) => (prev === "dark" ? "light" : "dark"))}
              title={theme === "dark" ? "Alternar para tema claro" : "Alternar para tema escuro"}
              aria-label={theme === "dark" ? "Alternar para tema claro" : "Alternar para tema escuro"}
            >
              {theme === "dark" ? "☀️" : "☾"}
            </button>
            <button
              className="button button--danger-ghost button--compact"
              onClick={handleLogout}
              title="Sair da conta"
              aria-label="Sair da conta"
            >
              Sair
            </button>
          </div>
        </div>
      </header>

      <main
        className={`page-shell${isSessionActive ? " page-shell--hidden" : ""}`}
        aria-busy={loading || (!hasLoaded && refreshing)}
      >
        {!hasToken && (
          <section className="notice notice--warning" aria-label="Autenticação necessária">
            <div className="notice__copy">
              <strong>Autenticação necessária</strong>
              <span>Informe o token do controller para acessar os dados do ambiente.</span>
            </div>
            <div className="inline-form">
              <input
                type="password"
                value={tokenInput}
                onChange={(event) => setTokenInput(event.target.value)}
                placeholder="Token do controller"
                aria-label="Token do controller"
              />
              <button
                className="button button--primary"
                onClick={handleSaveToken}
                disabled={!tokenInput.trim()}
              >
                Autenticar
              </button>
            </div>
          </section>
        )}

        {error && <div className="notice notice--error" role="alert">{error}</div>}

        {activeTab === "usuarios" ? (
          <Usuarios />
        ) : activeTab === "perfil" ? (
          <Perfil usuario={usuarioLogado ?? { nome: "", role: "", login: "", permissoes: [] }} />
        ) : activeTab === "settings" ? (
          <Configuracoes />
        ) : activeTab === "hosts" ? (
          <section className="content-section">
            <div className="page-heading">
              <div>
                <p className="eyebrow">VISÃO GERAL</p>
                <h1>Hosts</h1>
                <p className="page-heading__description">Gerencie dispositivos e inicie atendimentos remotos.</p>
              </div>
              <button
                className="button button--primary"
                disabled={!canManageHosts}
                title={!hasLoaded
                  ? "Aguarde a sincronização inicial."
                  : !hasToken
                    ? "Informe o token do controller para gerenciar hosts."
                    : undefined}
                onClick={() => {
                  setShowEnrollment((open) => !open);
                  setEnrollmentError(null);
                }}
              >
                <span className="button__plus" aria-hidden="true">+</span>
                Adicionar host
              </button>
            </div>

            <div className="metrics-grid">
              <article className="metric-card">
                <span className="metric-card__label">Hosts online</span>
                <strong className="metric-card__value">{visibleCount(hosts.length)}</strong>
                <span className="metric-card__hint"><span className="status-dot" /> Disponíveis para conexão</span>
              </article>
              <article className="metric-card">
                <span className="metric-card__label">Hosts cadastrados</span>
                <strong className="metric-card__value">{visibleCount(managedHosts.length)}</strong>
                <span className="metric-card__hint">Dispositivos vinculados</span>
              </article>
              <article className="metric-card">
                <span className="metric-card__label">Sessões registradas</span>
                <strong className="metric-card__value">{visibleCount(auditLogs.length)}</strong>
                <span className="metric-card__hint">Eventos de atendimento</span>
              </article>
            </div>

            {showEnrollment && (
              <section className="panel enrollment-panel">
                <div className="panel__heading">
                  <div>
                    <h2>Vincular novo host</h2>
                    <p>Gere um código de uso único para instalar o agente.</p>
                  </div>
                  <button type="button" className="icon-button" onClick={() => setShowEnrollment(false)} aria-label="Fechar cadastro">×</button>
                </div>
                <form
                  className="enrollment-form"
                  onSubmit={(event) => {
                    event.preventDefault();
                    void handleCreateEnrollment();
                  }}
                >
                  <label className="field">
                    <span>ID único do host</span>
                    <input
                      value={enrollmentHostId}
                      onChange={(event) => setEnrollmentHostId(event.target.value)}
                      placeholder="ex.: loja-02"
                      maxLength={64}
                      required
                    />
                  </label>
                  <label className="field">
                    <span>Identificação <em>Opcional</em></span>
                    <input
                      value={enrollmentHostname}
                      onChange={(event) => setEnrollmentHostname(event.target.value)}
                      placeholder="ex.: computador do caixa"
                      maxLength={128}
                    />
                  </label>
                  <button className="button button--primary" type="submit" disabled={!canManageHosts || creatingEnrollment}>
                    {creatingEnrollment ? "Gerando código..." : "Gerar código"}
                  </button>
                </form>
                {enrollmentError && <p className="inline-error" role="alert">{enrollmentError}</p>}
                {enrollmentCode && (
                  <div className="enrollment-code">
                    <div>
                      <strong>Código de instalação</strong>
                      <p>Uso único · expira às {enrollmentExpiresAt}</p>
                    </div>
                    <input
                      readOnly
                      value={enrollmentCode}
                      onFocus={(event) => event.currentTarget.select()}
                      aria-label="Código de instalação"
                    />
                    <div className="enrollment-code__actions">
                      <button className="button button--secondary" onClick={handleCopyEnrollmentCode}>
                        {codeCopied ? "Código copiado" : "Copiar código"}
                      </button>
                      {codeCopied && <span className="copy-feedback" role="status">Pronto para colar no host.</span>}
                    </div>
                  </div>
                )}
              </section>
            )}

            <section className="panel">
              <div className="panel__heading panel__heading--table">
                <div>
                  <h2>Dispositivos online</h2>
                  <p>{visibleCount(filteredHosts.length)} de {visibleCount(hosts.length)} hosts disponíveis</p>
                </div>
                <label className="search-field">
                  <span className="search-field__icon" aria-hidden="true">⌕</span>
                  <input
                    type="search"
                    value={search}
                    onChange={(event) => setSearch(event.target.value)}
                    placeholder="Buscar por ID ou identificação"
                    aria-label="Buscar hosts"
                  />
                </label>
              </div>
              <div className="table-scroll">
                <table className="data-table">
                  <thead>
                    <tr>
                      <th>Dispositivo</th>
                      <th>Conectado desde</th>
                      <th>Status</th>
                      <th className="table-action-column">Ação</th>
                    </tr>
                  </thead>
                  <tbody>
                    {!hasLoaded ? (
                      <tr>
                        <td colSpan={4}>
                          <div className="table-state" role="status">
                            <span className="loading-spinner" aria-hidden="true" />
                            Carregando hosts online...
                          </div>
                        </td>
                      </tr>
                    ) : filteredHosts.length === 0 ? (
                      <tr>
                        <td colSpan={4}>
                          <div className="empty-state">
                            <span className="empty-state__icon" aria-hidden="true">⌁</span>
                            <strong>
                              {!hasToken
                                ? "Autenticação necessária"
                                : search
                                  ? "Nenhum resultado encontrado"
                                  : error
                                    ? "Não foi possível carregar os hosts"
                                    : "Nenhum host online"}
                            </strong>
                            <span>
                              {!hasToken
                                ? "Informe o token do controller acima para carregar e administrar os dispositivos."
                                : search
                                  ? "Tente outro ID ou identificação."
                                  : error
                                    ? "Verifique a conexão e tente atualizar novamente."
                                    : managedHosts.length === 0
                                      ? "Cadastre o primeiro dispositivo para iniciar um atendimento."
                                      : "Os dispositivos cadastrados aparecerão aqui quando estiverem conectados."}
                            </span>
                            {!search && !error && hasToken && managedHosts.length === 0 && (
                              <button
                                className="button button--secondary button--compact"
                                disabled={!canManageHosts}
                                onClick={() => setShowEnrollment(true)}
                              >
                                Adicionar primeiro host
                              </button>
                            )}
                          </div>
                        </td>
                      </tr>
                    ) : filteredHosts.map((host) => (
                      <tr key={host.id}>
                        <td>
                          <div className="device-cell">
                            <span className="device-avatar" aria-hidden="true">{host.id.slice(0, 1).toUpperCase()}</span>
                            <span><strong>{host.id}</strong><small>{host.hostname || "Sem identificação"}</small></span>
                          </div>
                        </td>
                        <td>{host.connectedAt ? new Date(host.connectedAt).toLocaleString("pt-BR") : "—"}</td>
                        <td><span className="badge badge--online"><span className="status-dot" />{host.status || "Online"}</span></td>
                        <td className="table-action-column">
                          <button className="button button--primary button--compact" onClick={() => handleOpenSession(host)}>Conectar</button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>

            <section className="panel">
              <div className="panel__heading">
                <div>
                  <h2>Hosts cadastrados</h2>
                  <p>Dispositivos autorizados neste ambiente.</p>
                </div>
              </div>
              <div className="table-scroll">
                <table className="data-table">
                  <thead>
                    <tr><th>Dispositivo</th><th>Cadastrado em</th><th>Estado</th><th className="table-action-column">Ação</th></tr>
                  </thead>
                  <tbody>
                    {!hasLoaded ? (
                      <tr>
                        <td colSpan={4}>
                          <div className="table-state" role="status">
                            <span className="loading-spinner" aria-hidden="true" />
                            Carregando dispositivos cadastrados...
                          </div>
                        </td>
                      </tr>
                    ) : managedHosts.length === 0 ? (
                      <tr>
                        <td colSpan={4}>
                          <div className="empty-state empty-state--small">
                            <strong>
                              {!hasToken
                                ? "Autenticação necessária"
                                : error
                                  ? "Não foi possível carregar os dispositivos"
                                  : "Nenhum host cadastrado"}
                            </strong>
                            <span>
                              {!hasToken
                                ? "Informe o token do controller acima para consultar os dispositivos."
                                : error
                                  ? "Atualize a lista após verificar a conexão."
                                  : "Adicione um host para começar."}
                            </span>
                          </div>
                        </td>
                      </tr>
                    ) : managedHosts.map((host) => (
                      <tr key={host.id}>
                        <td><div className="device-cell"><span className="device-avatar device-avatar--muted" aria-hidden="true">{host.id.slice(0, 1).toUpperCase()}</span><span><strong>{host.id}</strong><small>{host.hostname || "Sem identificação"}</small></span></div></td>
                        <td>{host.createdAt ? new Date(host.createdAt).toLocaleString("pt-BR") : "—"}</td>
                        <td><span className={`badge ${host.status === "revoked" ? "badge--revoked" : "badge--neutral"}`}>{host.status === "revoked" ? "Revogado" : host.status}</span></td>
                        <td className="table-action-column">
                          <button
                            className="button button--danger-ghost button--compact"
                            onClick={() => requestHostRevocation(host)}
                            disabled={host.status === "revoked" || !hasToken}
                          >
                            {host.status === "revoked" ? "Revogado" : "Revogar"}
                          </button>
                        </td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          </section>
        ) : (
          <section className="content-section">
            <div className="page-heading">
              <div>
                <p className="eyebrow">ATIVIDADE</p>
                <h1>Auditoria</h1>
                <p className="page-heading__description">Histórico de sessões e atendimentos remotos.</p>
              </div>
              <span className="heading-count">{visibleCount(auditLogs.length)} registros</span>
            </div>
            <section className="panel">
              <div className="table-scroll">
                <table className="data-table">
                  <thead>
                    <tr><th>Sessão</th><th>Técnico</th><th>Host</th><th>Início</th><th>Término</th></tr>
                  </thead>
                  <tbody>
                    {!hasLoaded ? (
                      <tr>
                        <td colSpan={5}>
                          <div className="table-state" role="status">
                            <span className="loading-spinner" aria-hidden="true" />
                            Carregando auditoria...
                          </div>
                        </td>
                      </tr>
                    ) : auditLogs.length === 0 ? (
                      <tr>
                        <td colSpan={5}>
                          <div className="empty-state">
                            <span className="empty-state__icon" aria-hidden="true">≡</span>
                            <strong>
                              {!hasToken
                                ? "Autenticação necessária"
                                : error
                                  ? "Não foi possível carregar a auditoria"
                                  : "Nenhuma atividade registrada"}
                            </strong>
                            <span>
                              {!hasToken
                                ? "Informe o token do controller acima para consultar a auditoria."
                                : error
                                  ? "Tente atualizar após verificar a conexão."
                                  : "As sessões concluídas aparecerão aqui."}
                            </span>
                          </div>
                        </td>
                      </tr>
                    ) : auditLogs.map((log) => (
                      <tr key={log.session_id}>
                        <td><strong className="table-mono">{log.session_id}</strong></td>
                        <td>{log.controller_id}</td>
                        <td><strong>{log.host_id}</strong></td>
                        <td>{log.started_at ? new Date(log.started_at).toLocaleString("pt-BR") : "—"}</td>
                        <td>{log.ended_at ? new Date(log.ended_at).toLocaleString("pt-BR") : <span className="badge badge--online">Em andamento</span>}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </section>
          </section>
        )}
        <footer className="app-footer">Bip Connect <span>·</span> Painel administrativo</footer>
      </main>

      {openSessions.map((session) => {
        const isActive = activeTab === `session:${session.id}`;
        return (
          <div key={session.id} className={isActive ? "session-view" : "session-view session-view--hidden"}>
            <RemoteSessionTab
              hostId={session.id}
              hostname={session.hostname}
              isActive={isActive}
              onClose={() => handleCloseSession(session.id)}
              permissoes={usuarioLogado?.permissoes ?? []}
            />
          </div>
        );
      })}

      <dialog
        ref={revokeDialogRef}
        className="confirm-dialog"
        aria-labelledby="revoke-dialog-title"
        aria-describedby="revoke-dialog-description"
        onCancel={(event) => {
          event.preventDefault();
          if (revokingHostId === null) setPendingRevocation(null);
        }}
        onClose={() => setPendingRevocation(null)}
      >
        {pendingRevocation && (
          <>
            <span className="confirm-dialog__icon" aria-hidden="true">!</span>
            <h2 id="revoke-dialog-title">Revogar acesso do host?</h2>
            <p id="revoke-dialog-description">
              <strong>{pendingRevocation.id}</strong> será desconectado e não poderá iniciar novas sessões.
              Você poderá cadastrá-lo novamente depois.
            </p>
            <div className="confirm-dialog__actions">
              <button
                type="button"
                className="button button--secondary"
                autoFocus
                onClick={() => setPendingRevocation(null)}
                disabled={revokingHostId !== null}
              >
                Cancelar
              </button>
              <button
                type="button"
                className="button button--danger"
                onClick={() => void confirmHostRevocation()}
                disabled={revokingHostId === pendingRevocation.id}
              >
                {revokingHostId === pendingRevocation.id ? "Revogando..." : "Revogar host"}
              </button>
            </div>
          </>
        )}
      </dialog>
    </div>
  );
}
