import { useCallback, useState } from "react";
import { authService } from "../authservice";

export type LoginMode = "login" | "admin";

export default function Login({
  onAuthenticated,
  mode = "login",
}: {
  onAuthenticated: (nome: string, role: string, login: string, permissoes: string[]) => void;
  mode?: LoginMode;
}) {
  const [loginInput, setLoginInput] = useState("");
  const [senhaInput, setSenhaInput] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");

  const handleSubmit = useCallback(
    async (event: React.FormEvent) => {
      event.preventDefault();
      setError("");
      if (!loginInput.trim() || !senhaInput.trim()) {
        setError("Preencha todos os campos obrigatórios.");
        setLoading(false);
        return;
      }
      setLoading(true);
      try {
        const result = await authService.Login(loginInput.trim(), senhaInput);
        if (result.token) {
          onAuthenticated(result.nome, result.role, result.login, result.permissoes ?? []);
        }
      } catch (err) {
        const message = err instanceof Error ? err.message : "Falha ao autenticar";
        if (message.includes("usuário não encontrado") || message.includes("senha inválida")) {
          setError("Login ou senha incorretos.");
        } else {
          setError(message);
        }
      } finally {
        setLoading(false);
      }
    },
    [loginInput, senhaInput, onAuthenticated]
  );

  const isAdmin = mode === "admin";

  return (
    <div className="login-page">
      <div className="login-card">
        <div className="login-header">
          <span className="login-mark" aria-hidden="true">B</span>
          <div>
            <h1>{isAdmin ? "Administração de Usuários" : "Bip Connect"}</h1>
            <p>{isAdmin ? "Gerencie contas de administrador do painel." : "Acesse o painel de suporte remoto"}</p>
          </div>
        </div>

        <form className="login-form" onSubmit={handleSubmit}>
          <label className="field">
            <span>Usuário</span>
            <input
              type="text"
              value={loginInput}
              onChange={(e) => setLoginInput(e.target.value)}
              placeholder="ex.: admin"
              autoComplete="username"
              required
            />
          </label>
          <label className="field">
            <span>Senha</span>
            <input
              type="password"
              value={senhaInput}
              onChange={(e) => setSenhaInput(e.target.value)}
              placeholder="••••••••"
              autoComplete="current-password"
              required
            />
          </label>

          {error && <p className="inline-error" role="alert">{error}</p>}

          <button className="button button--primary" type="submit" disabled={loading}>
            {loading ? "Autenticando..." : isAdmin ? "Acessar administração" : "Entrar"}
          </button>
        </form>

        {!isAdmin && (
          <div className="login-footer">
            <p className="default-credentials">
              Primeiro acesso? Defina o administrador inicial via variáveis de
              ambiente <strong>BIP_ADMIN_LOGIN</strong> e
              <strong>BIP_ADMIN_SENHA</strong> antes da primeira execução.
            </p>
          </div>
        )}
      </div>
    </div>
  );
}
