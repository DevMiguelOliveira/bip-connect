import { useCallback, useEffect, useState } from "react";
import { AdminService } from "../bindings/github.com/DevMiguelOliveira/bip-connect/controller-app/services";
import { authService } from "../authservice";
import type { AdminConfig } from "../bindings/github.com/DevMiguelOliveira/bip-connect/controller-app/models";

export default function Configuracoes({ usuarioLogado }: { usuarioLogado?: { nome: string; role: string; login: string; permissoes: string[] } | null }) {
  const [tema, setTema] = useState<"light" | "dark">("dark");
  const [salvo, setSalvo] = useState(false);
  const [config, setConfig] = useState<AdminConfig | null>(null);
  const [updateChecking, setUpdateChecking] = useState(false);
  const [updateResult, setUpdateResult] = useState<string | null>(null);
  const [senhaAtual, setSenhaAtual] = useState("");
  const [novaSenha, setNovaSenha] = useState("");
  const [confirmarSenha, setConfirmarSenha] = useState("");
  const [alterandoSenha, setAlterandoSenha] = useState(false);
  const [senhaSalvo, setSenhaSalvo] = useState(false);
  const [senhaErro, setSenhaErro] = useState<string | null>(null);

  useEffect(() => {
    const saved = localStorage.getItem("bip-theme") as "light" | "dark" | null;
    if (saved) setTema(saved);
  }, []);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", tema);
    localStorage.setItem("bip-theme", tema);
    setSalvo(true);
    const timer = setTimeout(() => setSalvo(false), 1500);
    return () => clearTimeout(timer);
  }, [tema]);

  useEffect(() => {
    AdminService.GetConfig().then(setConfig).catch(() => setConfig(null));
  }, []);

  const handleAlternarTema = useCallback(() => {
    setTema((prev) => (prev === "dark" ? "light" : "dark"));
  }, []);

  const handleVerificarUpdate = useCallback(async () => {
    setUpdateChecking(true);
    setUpdateResult(null);
    try {
      const info = await AdminService.VerificarUpdateAdmin();
      if (info) {
        setUpdateResult(`Nova versão disponível: ${info.versao} (${info.tamanho} bytes). Atualização será aplicada automaticamente.`);
      } else {
        setUpdateResult("Você já está na versão mais recente.");
      }
    } catch (err) {
      setUpdateResult(err instanceof Error ? err.message : "Falha ao verificar atualizações.");
    } finally {
      setUpdateChecking(false);
    }
  }, []);

  const handleAlterarSenha = async (event: React.FormEvent) => {
    event.preventDefault();
    setSenhaErro(null);
    if (!senhaAtual || !novaSenha || !confirmarSenha) {
      setSenhaErro("Preencha todos os campos.");
      return;
    }
    if (novaSenha !== confirmarSenha) {
      setSenhaErro("As senhas não coincidem.");
      return;
    }
    if (novaSenha.length < 6) {
      setSenhaErro("A senha deve ter pelo menos 6 caracteres.");
      return;
    }
    setAlterandoSenha(true);
    try {
      const senhaCorreta = await authService.VerificarSenha(
        usuarioLogado?.login ?? "",
        senhaAtual
      );
      if (!senhaCorreta) {
        setSenhaErro("A senha atual informada não confere.");
        return;
      }
      await authService.RedefinirSenha(usuarioLogado?.login ?? "", novaSenha);
      setSenhaAtual("");
      setNovaSenha("");
      setConfirmarSenha("");
      setSenhaSalvo(true);
      setTimeout(() => setSenhaSalvo(false), 3000);
    } catch (err) {
      setSenhaErro(err instanceof Error ? err.message : "Falha ao alterar senha.");
    } finally {
      setAlterandoSenha(false);
    }
  };

  return (
    <section className="content-section">
      <div className="page-heading">
        <div>
          <p className="eyebrow">CONFIGURAÇÕES</p>
          <h1>Preferências do sistema</h1>
          <p className="page-heading__description">
            Ajuste a aparência, segurança e comportamento do painel Bip Connect.
          </p>
        </div>
      </div>

      {salvo && (
        <div className="notice notice--success" role="status">
          Configuração de aparência salva.
        </div>
      )}

      {senhaSalvo && (
        <div className="notice notice--success" role="status">
          Senha alterada com sucesso.
        </div>
      )}

      {senhaErro && (
        <div className="notice notice--error" role="alert">
          {senhaErro}
        </div>
      )}

      {updateResult && (
        <div className={`notice ${updateChecking ? "notice--warning" : "notice--success"}`} role="status">
          {updateResult}
        </div>
      )}

      <section className="panel">
        <div className="panel__heading">
          <div>
            <h2>Aparência</h2>
            <p>Escolha o tema visual do painel administrativo.</p>
          </div>
        </div>
        <div style={{ padding: "0 21px 19px" }}>
          <label
            className="field"
            style={{ display: "flex", alignItems: "center", gap: 10, fontSize: "13px", color: "var(--text)" }}
          >
            <input
              type="radio"
              name="tema"
              value="dark"
              checked={tema === "dark"}
              onChange={() => handleAlternarTema()}
            />
            <span>Escuro</span>
          </label>
          <label
            className="field"
            style={{ display: "flex", alignItems: "center", gap: 10, fontSize: "13px", color: "var(--text)" }}
          >
            <input
              type="radio"
              name="tema"
              value="light"
              checked={tema === "light"}
              onChange={() => handleAlternarTema()}
            />
            <span>Claro</span>
          </label>
          <p style={{ marginTop: 10, fontSize: "11px", color: "var(--muted)" }}>
            A alteração é aplicada imediatamente e lembrada na próxima abertura.
          </p>
        </div>
      </section>

      <section className="panel">
        <div className="panel__heading">
          <div>
            <h2>Segurança</h2>
            <p>Altere a senha da sua conta de administrador.</p>
          </div>
        </div>
        <div style={{ padding: "0 21px 19px" }}>
          <form onSubmit={handleAlterarSenha} style={{ display: "flex", flexDirection: "column", gap: 12, maxWidth: 400 }}>
            <label className="field">
              <span>Senha atual <em>Obrigatório</em></span>
              <input
                type="password"
                value={senhaAtual}
                onChange={(e) => setSenhaAtual(e.target.value)}
                placeholder="••••••••"
                required
              />
            </label>
            <label className="field">
              <span>Nova senha <em>Obrigatório</em></span>
              <input
                type="password"
                value={novaSenha}
                onChange={(e) => setNovaSenha(e.target.value)}
                placeholder="••••••••"
                minLength={6}
                required
              />
            </label>
            <label className="field">
              <span>Confirmar nova senha <em>Obrigatório</em></span>
              <input
                type="password"
                value={confirmarSenha}
                onChange={(e) => setConfirmarSenha(e.target.value)}
                placeholder="••••••••"
                minLength={6}
                required
              />
            </label>
            <button
              className="button button--primary"
              type="submit"
              disabled={alterandoSenha || !senhaAtual || !novaSenha || !confirmarSenha}
            >
              {alterandoSenha ? "Alterando..." : "Alterar senha"}
            </button>
          </form>
        </div>
      </section>

      <section className="panel">
        <div className="panel__heading">
          <div>
            <h2>Atualizações</h2>
            <p>Verifique e gerencie atualizações do painel administrativo.</p>
          </div>
        </div>
        <div style={{ padding: "0 21px 19px" }}>
          <div style={{ display: "flex", gap: 10, alignItems: "center", marginBottom: 12 }}>
            <button
              className="button button--primary"
              onClick={handleVerificarUpdate}
              disabled={updateChecking}
            >
              {updateChecking ? "Verificando..." : "Verificar atualizações agora"}
            </button>
            {config && (
              <span className="badge" style={{ fontSize: "11px", padding: "4px 8px" }}>
                Token configurado: {config.hasToken ? "Sim" : "Não"}
              </span>
            )}
          </div>
          <p style={{ fontSize: "11px", color: "var(--muted)" }}>
            O painel verifica automaticamente por novas atualizações a cada 6 horas.
            Quando uma atualização está disponível, ela é baixada e aplicada com reinício automático.
          </p>
        </div>
      </section>

      <section className="panel">
        <div className="panel__heading">
          <div>
            <h2>Sobre</h2>
            <p>Versão e informações do painel Bip Connect.</p>
          </div>
        </div>
        <div style={{ padding: "0 21px 19px", display: "grid", gap: 8 }}>
          <div style={{ display: "flex", justifyContent: "space-between", borderBottom: "1px solid var(--border-soft)", paddingBottom: 6 }}>
            <span style={{ fontSize: "12px", color: "var(--muted)" }}>Aplicativo</span>
            <span style={{ fontSize: "12px", fontWeight: 600, color: "var(--text)" }}>Bip Connect Admin</span>
          </div>
          <div style={{ display: "flex", justifyContent: "space-between", borderBottom: "1px solid var(--border-soft)", paddingBottom: 6 }}>
            <span style={{ fontSize: "12px", color: "var(--muted)" }}>Versão</span>
            <span style={{ fontSize: "12px", fontWeight: 600, color: "var(--text)" }}>1.0.0</span>
          </div>
          <div style={{ display: "flex", justifyContent: "space-between", paddingTop: 6 }}>
            <span style={{ fontSize: "12px", color: "var(--muted)" }}>Framework</span>
            <span style={{ fontSize: "12px", fontWeight: 600, color: "var(--text)" }}>Wails v3 · React · TypeScript</span>
          </div>
          <div style={{ display: "flex", justifyContent: "space-between", paddingTop: 6 }}>
            <span style={{ fontSize: "12px", color: "var(--muted)" }}>Modo de tema</span>
            <span style={{ fontSize: "12px", fontWeight: 600, color: "var(--text)" }}>{tema === "dark" ? "Escuro" : "Claro"}</span>
          </div>
        </div>
      </section>
    </section>
  );
}
