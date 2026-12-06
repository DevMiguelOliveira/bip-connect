import { cleanup, render, screen, fireEvent } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import Usuarios from "./Usuarios";

// Mock do authService (wrapper de compatibilidade)
const authService = vi.hoisted(() => ({
  ListarUsuarios: vi.fn(),
  CriarUsuario: vi.fn(),
  AtualizarPermissoesUsuario: vi.fn(),
  AtivarDesativarUsuario: vi.fn(),
  RemoverUsuario: vi.fn(),
}));

vi.mock("../authservice", () => ({
  authService,
}));

afterEach(cleanup);

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.clear();
});

const mockUsuarios = [
  {
    id: "1",
    login: "admin",
    nome: "Administrador",
    role: "admin" as const,
    ativo: true,
    permissoes: ["visual", "controle", "arquivos"],
  },
  {
    id: "2",
    login: "tecnico",
    nome: "Técnico",
    role: "operador" as const,
    ativo: true,
    permissoes: ["visual", "controle"],
  },
];

describe("Usuarios", () => {
  it("carrega a lista de usuários ao montar", async () => {
    authService.ListarUsuarios.mockResolvedValue(mockUsuarios);

    render(<Usuarios />);

    await vi.waitFor(() => {
      expect(screen.getByText("admin")).toBeTruthy();
      expect(screen.getByText("tecnico")).toBeTruthy();
    });
    expect(authService.ListarUsuarios).toHaveBeenCalledTimes(1);
  });

  it("cria um novo usuário com dados válidos", async () => {
    authService.ListarUsuarios.mockResolvedValue(mockUsuarios);
    authService.CriarUsuario.mockResolvedValue(undefined);

    render(<Usuarios />);

    await vi.waitFor(() => {
      expect(screen.getByText("admin")).toBeTruthy();
    });

    fireEvent.change(screen.getByLabelText(/login/i), {
      target: { value: "novo" },
    });
    fireEvent.change(screen.getByLabelText(/nome/i), {
      target: { value: "Novo" },
    });
    fireEvent.change(screen.getByLabelText(/senha/i), {
      target: { value: "senha123" },
    });

    fireEvent.click(screen.getByRole("button", { name: /criar usuário/i }));

    await vi.waitFor(() => {
      expect(authService.CriarUsuario).toHaveBeenCalledWith({
        login: "novo",
        nome: "Novo",
        role: "operador",
        senha: "senha123",
        permissoes: ["controle"],
      });
    });
  });

  it("não cria usuário com campos obrigatórios vazios", async () => {
    authService.ListarUsuarios.mockResolvedValue(mockUsuarios);

    render(<Usuarios />);

    await vi.waitFor(() => {
      expect(screen.getByText("admin")).toBeTruthy();
    });

    // O botão "Criar usuário" fica disabled pelo HTML5 required quando os
    // campos obrigatórios estão vazios, então o submit não é disparado e
    // authService.CriarUsuario não deve ser chamado.
    const btnCriar = screen.getByRole("button", { name: /criar usuário/i }) as HTMLButtonElement;
    expect(btnCriar.disabled).toBe(true);
    expect(authService.CriarUsuario).not.toHaveBeenCalled();
  });

  it("atualiza permissões de um usuário", async () => {
    authService.ListarUsuarios.mockResolvedValue(mockUsuarios);
    authService.AtualizarPermissoesUsuario.mockResolvedValue(undefined);

    render(<Usuarios />);

    await vi.waitFor(() => {
      expect(screen.getByText("tecnico")).toBeTruthy();
    });

    fireEvent.click(screen.getAllByRole("button", { name: /permissões/i })[1]);

    fireEvent.click(screen.getByRole("button", { name: /salvar/i }));

    await vi.waitFor(() => {
      expect(authService.AtualizarPermissoesUsuario).toHaveBeenCalledWith(
        "tecnico",
        expect.arrayContaining(["visual", "controle"])
      );
    });
  });

  it("ativa e desativa um usuário", async () => {
    authService.ListarUsuarios.mockResolvedValue(mockUsuarios);
    authService.AtivarDesativarUsuario.mockResolvedValue(undefined);

    render(<Usuarios />);

    await vi.waitFor(() => {
      expect(screen.getByText("tecnico")).toBeTruthy();
    });

    fireEvent.click(screen.getAllByRole("button", { name: /desativar/i })[1]);

    await vi.waitFor(() => {
      expect(authService.AtivarDesativarUsuario).toHaveBeenCalledWith("tecnico", false);
    });
  });

  it("não permite remover o único administrador ativo", async () => {
    const unicoAdmin = [
      {
        id: "1",
        login: "admin",
        nome: "Administrador",
        role: "admin" as const,
        ativo: true,
        permissoes: ["visual", "controle", "arquivos"],
      },
    ];
    authService.ListarUsuarios.mockResolvedValue(unicoAdmin);
    authService.RemoverUsuario.mockResolvedValue(undefined);

    render(<Usuarios />);

    await vi.waitFor(() => {
      expect(screen.getByText("admin")).toBeTruthy();
    });

    const btnRemover = screen.getByRole("button", { name: /remover/i }) as HTMLButtonElement;
    expect(btnRemover.disabled).toBe(true);
  });

  it("remove um usuário que não é o único admin", async () => {
    authService.ListarUsuarios.mockResolvedValue(mockUsuarios);
    authService.RemoverUsuario.mockResolvedValue(undefined);

    render(<Usuarios />);

    await vi.waitFor(() => {
      expect(screen.getByText("tecnico")).toBeTruthy();
    });

    fireEvent.click(screen.getAllByRole("button", { name: /remover/i })[1]);
    fireEvent.click(screen.getByRole("button", { name: /confirmar/i }));

    await vi.waitFor(() => {
      expect(authService.RemoverUsuario).toHaveBeenCalledWith("tecnico");
    });
  });
});
