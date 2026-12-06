import { useState } from "react";

type UsuarioPerfil = {
  nome: string;
  role: string;
  login: string;
  permissoes: string[];
};

export default function Perfil({ usuario }: { usuario: UsuarioPerfil }) {
  const [editando, setEditando] = useState(false);
  const [novoNome, setNovoNome] = useState(usuario.nome);
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);

  const permissoesLabel = (p: string) => {
    switch (p) {
      case "visual": return "Visualizar telas";
      case "controle": return "Controlar remoto";
      case "arquivos": return "Transferir arquivos";
      default: return p;
    }
  };

  const handleSalvar = async (event: React.FormEvent) => {
    event.preventDefault();
    setError(null);
    if (!novoNome.trim()) {
      setError("Informe o nome.");
      return;
    }
    try {
      setSaved(false);
      // Atualiza o nome no localStorage
      const atualizado = { ...usuario, nome: novoNome.trim() };
      localStorage.setItem("bip-usuario-logado", JSON.stringify(atualizado));
      setSaved(true);
      setEditando(false);
      setTimeout(() => setSaved(false), 2000);
    } catch {
      setError("Não foi possível salvar o perfil.");
    }
  };

  const roleLabel = usuario.role === "admin" ? "Administrador" : "Operador";

  return (
    <section className="content-section">
      <div className="page-heading">
        <div>
          <p className="eyebrow">PERFIL</p>
          <h1>Minhas informações</h1>
          <p className="page-heading__description">
            Visualize e edite os dados da sua conta no painel Bip Connect.
          </p>
        </div>
      </div>

      {error && <div className="notice notice--error" role="alert">{error}</div>}
      {saved && (
        <div className="notice notice--success" role="status">
          Alterações salvas com sucesso.
        </div>
      )}

      <section className="panel">
        <div className="panel__heading">
          <div>
            <h2>Dados do usuário</h2>
            <p>{usuario.login} · {roleLabel}</p>
          </div>
        </div>
        <form className="enrollment-form" onSubmit={handleSalvar}>
          <label className="field">
            <span>Nome <em>Obrigatório</em></span>
            <input
              value={novoNome}
              onChange={(e) => setNovoNome(e.target.value)}
              placeholder="Nome completo"
              maxLength={128}
              required
              disabled={!editando}
            />
          </label>
          <label className="field">
            <span>Login</span>
            <input
              value={usuario.login}
              readOnly
              placeholder="Não pode ser alterado"
            />
          </label>
          <label className="field">
            <span>Papel no sistema</span>
            <input
              value={roleLabel}
              readOnly
            />
          </label>
          <label className="field">
            <span>Permissões</span>
            <div style={{ display: "flex", flexWrap: "wrap", gap: 8, marginTop: 4 }}>
              {(usuario.permissoes ?? []).map((p) => (
                <span
                  key={p}
                  className={`badge ${usuario.permissoes.includes("controle") ? "badge--online" : "badge--neutral"}`}
                >
                  {permissoesLabel(p)}
                </span>
              ))}
              {usuario.permissoes.length === 0 && <span className="badge badge--neutral">—</span>}
            </div>
          </label>
          {editando ? (
            <div style={{ display: "flex", gap: 8, marginTop: 4 }}>
              <button className="button button--primary" type="submit">
                Salvar
              </button>
              <button
                className="button button--secondary button--compact"
                type="button"
                onClick={() => {
                  setNovoNome(usuario.nome);
                  setEditando(false);
                  setError(null);
                }}
              >
                Cancelar
              </button>
            </div>
          ) : (
            <button
              className="button button--secondary button--compact"
              type="button"
              onClick={() => {
                setNovoNome(usuario.nome);
                setEditando(true);
              }}
            >
              Editar nome
            </button>
          )}
        </form>
      </section>

      <section className="panel">
        <div className="panel__heading">
          <div>
            <h2>Sessão atual</h2>
            <p>Você está autenticado no painel administrativo.</p>
          </div>
        </div>
        <div style={{ padding: "0 21px 19px" }}>
          <p style={{ margin: 0, fontSize: "12px", color: "var(--muted)" }}>
            Token de autenticação armazenado localmente. Use "Sair" para encerrar
            a sessão e retornar à tela de login.
          </p>
        </div>
      </section>
    </section>
  );
}
