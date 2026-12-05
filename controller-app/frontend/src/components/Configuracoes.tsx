import { useCallback, useEffect, useState } from "react";

export default function Configuracoes() {
  const [tema, setTema] = useState<"light" | "dark">("dark");
  const [salvo, setSalvo] = useState(false);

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

  const handleAlternarTema = useCallback(() => {
    setTema((prev) => (prev === "dark" ? "light" : "dark"));
  }, []);

  return (
    <section className="content-section">
      <div className="page-heading">
        <div>
          <p className="eyebrow">CONFIGURAÇÕES</p>
          <h1>Preferências do sistema</h1>
          <p className="page-heading__description">
            Ajuste a aparência e o comportamento do painel Bip Connect.
          </p>
        </div>
      </div>

      {salvo && (
        <div className="notice notice--success" role="status">
          Configuração salva.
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
        </div>
      </section>
    </section>
  );
}
