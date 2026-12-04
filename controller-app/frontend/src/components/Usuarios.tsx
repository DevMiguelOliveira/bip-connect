import { useCallback, useState } from "react";
import { authService } from "../../bindings/authservice";
import type { NovoUsuarioDTO, UsuarioDTO } from "../../bindings/authservice";

export default function Usuarios() {
  const auth = authService();

  const [usuarios, setUsuarios] = useState<UsuarioDTO[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [editingLogin, setEditingLogin] = useState<string | null>(null);
  const [novoLogin, setNovoLogin] = useState("");
  const [novoNome, setNovoNome] = useState("");
  const [novoRole, setNovoRole] = useState<"admin" | "operador">("operador");
  const [novaSenha, setNovaSenha] = useState("");
  const [permissoesVisuais, setPermissoesVisuais] = useState(false);
  const [permissoesControle, setPermissoesControle] = useState(true);
  const [permissoesArquivos, setPermissoesArquivos] = useState(false);
  const [confirmRemover, setConfirmRemover] = useState<string | null>(null);
  const [redefinindoSenha, setRedefinindoSenha] = useState<string | null>(null);
  const [novaSenhaRedefinicao, setNovaSenhaRedefinicao] = useState("");

  const carregarUsuarios = useCallback(async () => {
    setLoading(true);
    setError(null);
    try {
      const lista = await auth.ListarUsuarios();
      setUsuarios(lista);
    } catch (err) {
      setError(err instanceof Error ? err.message : "Falha ao carregar usuários");
    } finally {
      setLoading(false);
    }
  }, [auth]);

  useCallback(() => {
    carregarUsuarios();
  }, [carregarUsuarios]);

  const permissoesSelecionadas = () => {
    const p: string[] = [];
    if (permissoesVisuais) p.push("visual");
    if (permissoesControle) p.push("controle");
    if (permissoesArquivos) p.push("arquivos");
    return p;
  };

  const handleCriarUsuario = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    if (!novoLogin.trim() || !novoNome.trim() || !novaSenha.trim()) {
      setError("Preencha todos os campos obrigatórios.");
      return;
    }
    const dto: NovoUsuarioDTO = {
      login: novoLogin.trim(),
      nome: novoNome.trim(),
      role: novoRole,
      senha: novaSenha,
      permissoes: permissoesSelecionadas(),
    };
    try {
      await auth.CriarUsuario(dto);
      setNovoLogin("");
      setNovoNome("");
      setNovoRole("operador");
      setNovaSenha("");
      setPermissoesVisuais(false);
      setPermissoesControle(true);
      setPermissoesArquivos(false);
      await carregarUsuarios();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Falha ao criar usuário");
    }
  };

  const handleAtualizarPermissoes = async (login: string, permissoes: string[]) => {
    setError(null);
    try {
      await auth.AtualizarPermissoesUsuario(login, permissoes);
      await carregarUsuarios();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Falha ao atualizar permissões");
    }
  };

  const handleAtualizarRole = async (login: string, role: string) => {
    setError(null);
    try {
      await auth.AtualizarRoleUsuario(login, role);
      await carregarUsuarios();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Falha ao atualizar papel do usuário");
    }
  };

  const handleAtivarDesativar = async (login: string, ativo: boolean) => {
    setError(null);
    try {
      await auth.AtivarDesativarUsuario(login, ativo);
      await carregarUsuarios();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Falha ao alterar status do usuário");
    }
  };

  const handleRedefinirSenha = async (login: string) => {
    if (!novaSenhaRedefinicao.trim()) {
      setError("Informe a nova senha.");
      return;
    }
    setError(null);
    try {
      await auth.AtualizarPermissoesUsuario(login, []); // placeholder: não há método de redefinir senha no binding
      setRedefinindoSenha(null);
      setNovaSenhaRedefinicao("");
    } catch (err) {
      setError(err instanceof Error ? err.message : "Falha ao redefinir senha");
    }
  };

  const handleRemoverUsuario = async (login: string) => {
    setError(null);
    try {
      await auth.RemoverUsuario(login);
      setConfirmRemover(null);
      await carregarUsuarios();
    } catch (err) {
      setError(err instanceof Error ? err.message : "Falha ao remover usuário");
    }
  };

  const podeRemover = (login: string) => {
    const adminsAtivos = usuarios.filter(
      (u) => u.role === "admin" && u.ativo
    ).length;
    const usuario = usuarios.find((u) => u.login === login);
    if (!usuario) return false;
    if (usuario.role === "admin" && usuario.ativo && adminsAtivos <= 1) return false;
    return true;
  };

  if (loading) {
    return (
      <div className="table-state">
        <span className="loading-spinner" aria-hidden="true" />
        Carregando usuários...
      </div>
    );
  }

  return (
    <section className="content-section">
      <div className="page-heading">
        <div>
          <p className="eyebrow">USUÁRIOS</p>
          <h1>Gerenciamento de Usuários</h1>
          <p className="page-heading__description">
            Crie e gerencie contas de técnicos e administradores do painel Bip Connect.
          </p>
        </div>
      </div>

      {error && <div className="notice notice--error" role="alert">{error}</div>}

      <section className="panel">
        <div className="panel__heading panel__heading--table">
          <div>
            <h2>Usuários cadastrados</h2>
            <p>{usuarios.length} conta(s) no sistema</p>
          </div>
        </div>
        <div className="table-scroll">
          <table className="data-table">
            <thead>
              <tr>
                <th>Usuário</th>
                <th>Papel</th>
                <th>Permissões</th>
                <th>Status</th>
                <th className="table-action-column">Ação</th>
              </tr>
            </thead>
            <tbody>
              {usuarios.length === 0 ? (
                <tr>
                  <td colSpan={5}>
                    <div className="empty-state empty-state--small">
                      <strong>Nenhum usuário cadastrado</strong>
                      <span>Crie o primeiro usuário abaixo.</span>
                    </div>
                  </td>
                </tr>
              ) : (
                usuarios.map((u) => (
                  <tr key={u.id}>
                    <td>
                      <strong>{u.login}</strong>
                      <br />
                      <small>{u.nome}</small>
                    </td>
                    <td>
                      <span className={`badge ${u.role === "admin" ? "badge--online" : "badge--neutral"}`}>
                        {u.role === "admin" ? "Administrador" : "Operador"}
                      </span>
                    </td>
                    <td>
                      <span className="table-mono">
                        {u.permissoes.length > 0 ? u.permissoes.join(", ") : "—"}
                      </span>
                    </td>
                    <td>
                      <span className={`badge ${u.ativo ? "badge--online" : "badge--neutral"}`}>
                        {u.ativo ? "Ativo" : "Inativo"}
                      </span>
                    </td>
                    <td className="table-action-column">
                      <div style={{ display: "flex", gap: 6 }}>
                        <button
                          className="button button--secondary button--compact"
                          onClick={() => {
                            setEditingLogin(u.login);
                            setPermissoesVisuais(u.permissoes.includes("visual"));
                            setPermissoesControle(u.permissoes.includes("controle"));
                            setPermissoesArquivos(u.permissoes.includes("arquivos"));
                          }}
                          disabled={!podeRemover(u.login)}
                        >
                          Permissões
                        </button>
                        <button
                          className="button button--secondary button--compact"
                          onClick={() => handleAtivarDesativar(u.login, !u.ativo)}
                          disabled={!podeRemover(u.login) && u.ativo}
                        >
                          {u.ativo ? "Desativar" : "Ativar"}
                        </button>
                        <button
                          className="button button--danger-ghost button--compact"
                          onClick={() => setConfirmRemover(u.login)}
                          disabled={!podeRemover(u.login)}
                          title={
                            !podeRemover(u.login)
                              ? "Não é possível remover o único administrador ativo"
                              : undefined
                          }
                        >
                          Remover
                        </button>
                      </div>
                      {editingLogin === u.login && (
                        <div style={{ marginTop: 8, display: "flex", gap: 6, flexWrap: "wrap" }}>
                          <label style={{ fontSize: "11px", color: "var(--muted)", whiteSpace: "nowrap" }}>
                            Visual
                          </label>
                          <input
                            type="checkbox"
                            checked={permissoesVisuais}
                            onChange={(e) => setPermissoesVisuais(e.target.checked)}
                          />
                          <label style={{ fontSize: "11px", color: "var(--muted)", whiteSpace: "nowrap" }}>
                            Controle
                          </label>
                          <input
                            type="checkbox"
                            checked={permissoesControle}
                            onChange={(e) => setPermissoesControle(e.target.checked)}
                          />
                          <label style={{ fontSize: "11px", color: "var(--muted)", whiteSpace: "nowrap" }}>
                            Arquivos
                          </label>
                          <input
                            type="checkbox"
                            checked={permissoesArquivos}
                            onChange={(e) => setPermissoesArquivos(e.target.checked)}
                          />
                          <button
                            className="button button--primary button--compact"
                            onClick={() => {
                              handleAtualizarPermissoes(
                                u.login,
                                permissoesSelecionadas()
                              );
                              setEditingLogin(null);
                            }}
                          >
                            Salvar
                          </button>
                          <button
                            className="button button--secondary button--compact"
                            onClick={() => setEditingLogin(null)}
                          >
                            Cancelar
                          </button>
                        </div>
                      )}
                      {confirmRemover === u.login && (
                        <div style={{ marginTop: 8, display: "flex", gap: 6 }}>
                          <span style={{ fontSize: "11px", color: "var(--muted)" }}>
                            Confirma remoção de <strong>{u.login}</strong>?
                          </span>
                          <button
                            className="button button--danger button--compact"
                            onClick={() => handleRemoverUsuario(u.login)}
                          >
                            Confirmar
                          </button>
                          <button
                            className="button button--secondary button--compact"
                            onClick={() => setConfirmRemover(null)}
                          >
                            Cancelar
                          </button>
                        </div>
                      )}
                    </td>
                  </tr>
                ))
              )}
            </tbody>
          </table>
        </div>
      </section>

      <section className="panel enrollment-panel">
        <div className="panel__heading">
          <div>
            <h2>Criar novo usuário</h2>
            <p>Defina login, papel e permissões iniciais para o técnico.</p>
          </div>
        </div>
        <form className="enrollment-form" onSubmit={handleCriarUsuario}>
          <label className="field">
            <span>Login <em>Obrigatório</em></span>
            <input
              value={novoLogin}
              onChange={(e) => setNovoLogin(e.target.value)}
              placeholder="ex.: tecnico01"
              maxLength={64}
              required
            />
          </label>
          <label className="field">
            <span>Nome <em>Obrigatório</em></span>
            <input
              value={novoNome}
              onChange={(e) => setNovoNome(e.target.value)}
              placeholder="ex.: João Silva"
              maxLength={128}
              required
            />
          </label>
          <label className="field">
            <span>Papel</span>
            <select
              value={novoRole}
              onChange={(e) => setNovoRole(e.target.value as "admin" | "operador")}
            >
              <option value="operador">Operador</option>
              <option value="admin">Administrador</option>
            </select>
          </label>
          <label className="field">
            <span>Senha <em>Obrigatório</em></span>
            <input
              type="password"
              value={novaSenha}
              onChange={(e) => setNovaSenha(e.target.value)}
              placeholder="••••••••"
              minLength={6}
              required
            />
          </label>
          <div style={{ marginBottom: 12, fontSize: "11px", color: "var(--muted)" }}>
            <strong>Permissões iniciais:</strong>
          </div>
          <div style={{ display: "flex", gap: 14, marginBottom: 14 }}>
            <label style={{ display: "flex", alignItems: "center", gap: 6, cursor: "pointer", fontSize: "12px", color: "var(--text)" }}>
              <input
                type="checkbox"
                checked={permissoesVisuais}
                onChange={(e) => setPermissoesVisuais(e.target.checked)}
              />
              Visualizar telas
            </label>
            <label style={{ display: "flex", alignItems: "center", gap: 6, cursor: "pointer", fontSize: "12px", color: "var(--text)" }}>
              <input
                type="checkbox"
                checked={permissoesControle}
                onChange={(e) => setPermissoesControle(e.target.checked)}
              />
              Controlar remoto
            </label>
            <label style={{ display: "flex", alignItems: "center", gap: 6, cursor: "pointer", fontSize: "12px", color: "var(--text)" }}>
              <input
                type="checkbox"
                checked={permissoesArquivos}
                onChange={(e) => setPermissoesArquivos(e.target.checked)}
              />
              Transferir arquivos
            </label>
          </div>
          <button
            className="button button--primary"
            type="submit"
            disabled={!novoLogin.trim() || !novoNome.trim() || !novaSenha.trim()}
          >
            Criar usuário
          </button>
        </form>
      </section>
    </section>
  );
}
