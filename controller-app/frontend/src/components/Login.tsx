import { useCallback, useState } from "react";
import { authService } from "../authservice";

export type LoginMode = "login" | "admin";

type AnimState = "idle" | "success" | "error";

export default function Login({
  onAuthenticated,
  mode = "login",
}: {
  onAuthenticated: (nome: string, role: string, login: string, permissoes: string[], token?: string) => void;
  mode?: LoginMode;
}) {
  const [loginInput, setLoginInput] = useState("");
  const [senhaInput, setSenhaInput] = useState("");
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [animState, setAnimState] = useState<AnimState>("idle");

  const handleSubmit = useCallback(
    async (event: React.FormEvent) => {
      event.preventDefault();
      setError("");
      setAnimState("idle");
      if (!loginInput.trim() || !senhaInput.trim()) {
        setError("Preencha todos os campos obrigatórios.");
        setAnimState("error");
        setLoading(false);
        return;
      }
      setLoading(true);
      try {
        const result = await authService.Login(loginInput.trim(), senhaInput);
        if (result.token) {
          setAnimState("success");
          onAuthenticated(result.nome, result.role, result.login, result.permissoes ?? [], result.token);
        }
      } catch (err) {
        const message = err instanceof Error ? err.message : "Falha ao autenticar";
        if (message.includes("usuário não encontrado") || message.includes("senha inválida")) {
          setError("Login ou senha incorretos.");
        } else {
          setError(message);
        }
        setAnimState("error");
      } finally {
        setLoading(false);
      }
    },
    [loginInput, senhaInput, onAuthenticated]
  );

  const isAdmin = mode === "admin";
  const markAria = animState === "success" ? "✓" : animState === "error" ? "!" : "B";

  return (
    <div className={`login-page${!isAdmin ? " login-page--main" : ""}`}>
      <div className="login-card">
        <header
          className={`login-header drag-region${animState !== "idle" ? ` login-header--${animState}` : ""}`}
        >
          <span className="login-mark" aria-hidden="true">{markAria}</span>
          <div>
            <h1>{isAdmin ? "Administração de Usuários" : "Bip Connect"}</h1>
            <p>{isAdmin ? "Gerencie contas de administrador do painel." : "Acesse o painel de suporte remoto"}</p>
          </div>
        </header>

        <form className="login-form" onSubmit={handleSubmit}>
          <label className={`field${animState === "error" ? " field--error" : ""}`}>
            <span>Usuário</span>
            <input
              type="text"
              value={loginInput}
              onChange={(e) => {
                setLoginInput(e.target.value);
                if (animState === "error") setAnimState("idle");
              }}
              placeholder="ex.: admin"
              autoComplete="username"
              required
            />
          </label>
          <label className={`field${animState === "error" ? " field--error" : ""}`}>
            <span>Senha</span>
            <input
              type="password"
              value={senhaInput}
              onChange={(e) => {
                setSenhaInput(e.target.value);
                if (animState === "error") setAnimState("idle");
              }}
              placeholder="••••••••"
              autoComplete="current-password"
              required
            />
          </label>

          {error && (
            <p className={`inline-error${animState === "error" ? " inline-error--show" : ""}`} role="alert">
              {error}
            </p>
          )}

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
