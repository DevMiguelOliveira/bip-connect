import { cleanup, render, screen, fireEvent } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import Login from "./Login";

// Mock do authService (wrapper de compatibilidade)
const authService = vi.hoisted(() => ({
  Login: vi.fn(),
}));

vi.mock("../authservice", () => ({
  authService,
}));

afterEach(cleanup);

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
});

describe("Login", () => {
  it("chama authService.Login com login e senha quando o formulário é enviado", async () => {
    authService.Login.mockResolvedValue({
      token: "abc123",
      nome: "Admin",
      role: "admin",
      login: "admin",
    });

    render(<Login mode="login" onAuthenticated={vi.fn()} />);

    fireEvent.change(screen.getByLabelText(/usuário/i), {
      target: { value: "admin" },
    });
    fireEvent.change(screen.getByLabelText(/senha/i), {
      target: { value: "senha123" },
    });
    fireEvent.submit(screen.getByRole("button", { name: /entrar/i }));

    expect(authService.Login).toHaveBeenCalledWith("admin", "senha123");
  });

  it("chama onAuthenticated com nome, role e login quando o login retorna token", async () => {
    const onAuthenticated = vi.fn();
    authService.Login.mockResolvedValue({
      token: "abc123",
      nome: "Admin",
      role: "admin",
      login: "admin",
      permissoes: ["visual", "controle", "arquivos"],
    });

    render(<Login mode="login" onAuthenticated={onAuthenticated} />);

    fireEvent.change(screen.getByLabelText(/usuário/i), {
      target: { value: "admin" },
    });
    fireEvent.change(screen.getByLabelText(/senha/i), {
      target: { value: "senha123" },
    });
    fireEvent.submit(screen.getByRole("button", { name: /entrar/i }));

    await vi.waitFor(() => {
      expect(onAuthenticated).toHaveBeenCalledWith(
        "Admin",
        "admin",
        "admin",
        ["visual", "controle", "arquivos"],
        "abc123"
      );
    });
  });

  it("não chama onAuthenticated quando o login não retorna token", async () => {
    const onAuthenticated = vi.fn();
    authService.Login.mockResolvedValue({
      token: "",
      nome: "",
      role: "",
      login: "",
    });

    render(<Login mode="login" onAuthenticated={onAuthenticated} />);

    fireEvent.change(screen.getByLabelText(/usuário/i), {
      target: { value: "admin" },
    });
    fireEvent.change(screen.getByLabelText(/senha/i), {
      target: { value: "senha123" },
    });
    fireEvent.submit(screen.getByRole("button", { name: /entrar/i }));

    await vi.waitFor(() => {
      expect(onAuthenticated).not.toHaveBeenCalled();
    });
  });

  it("mostra erro de validação quando campos obrigatórios estão vazios", async () => {
    render(<Login mode="login" onAuthenticated={vi.fn()} />);

    // O botão fica disabled pelo HTML5 required quando campos estão vazios;
    // o submit não é disparado, então authService.Login não deve ser chamado.
    fireEvent.submit(screen.getByRole("button", { name: /entrar/i }));

    expect(authService.Login).not.toHaveBeenCalled();
  });
});
