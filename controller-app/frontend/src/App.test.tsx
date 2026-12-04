// Runtime validation coverage for: admin dashboard authentication and host enrollment
import { cleanup, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import App from "./App";

const adminService = vi.hoisted(() => ({
  CreateHostEnrollment: vi.fn(),
  GetConfig: vi.fn(),
  ListAuditLogs: vi.fn(),
  ListHosts: vi.fn(),
  ListManagedHosts: vi.fn(),
  RevokeHost: vi.fn(),
  SetAuthToken: vi.fn(),
}));

vi.mock("../bindings/github.com/DevMiguelOliveira/bip-connect/controller-app", () => ({ AdminService: adminService }));

afterEach(cleanup);

function getMetricValue(label: string): string | null {
  const metricLabel = screen.getAllByText(label).find((element) =>
    element.classList.contains("metric-card__label")
  );
  return metricLabel?.closest("article")?.querySelector(".metric-card__value")?.textContent ?? null;
}

beforeEach(() => {
  vi.clearAllMocks();
  localStorage.setItem("bip-auth-token", "logado");
  adminService.GetConfig.mockResolvedValue({ hasToken: true });
  adminService.ListAuditLogs.mockResolvedValue([]);
  adminService.ListHosts.mockResolvedValue([]);
  adminService.ListManagedHosts.mockResolvedValue([]);
});

describe("admin dashboard", () => {
  it("does not show zero counts while the initial data load is pending", async () => {
    adminService.ListHosts.mockResolvedValue([]);
    adminService.ListAuditLogs.mockResolvedValue([]);
    adminService.ListManagedHosts.mockResolvedValue([]);

    render(<App />);

    expect(screen.getByText("Carregando dados")).toBeTruthy();
    expect(screen.getByRole("navigation", { name: "Navegação principal" }).textContent).toContain("Hosts —");
    expect(screen.getByRole("button", { name: "Adicionar host" }).hasAttribute("disabled")).toBe(true);
    expect(getMetricValue("Hosts online")).toBe("—");
    expect(getMetricValue("Hosts cadastrados")).toBe("—");
    expect(getMetricValue("Sessões registradas")).toBe("—");

    await waitFor(() => {
      expect(getMetricValue("Hosts online")).toBe("0");
      expect(getMetricValue("Hosts cadastrados")).toBe("0");
      expect(getMetricValue("Sessões registradas")).toBe("0");
    });
  });

  it("blocks host management until the controller token is configured", async () => {
    adminService.GetConfig.mockResolvedValue({ hasToken: false });

    render(<App />);

    expect(await screen.findByRole("region", { name: "Autenticação necessária" })).toBeTruthy();
    expect(
      screen.getAllByRole("button", { name: /Adicionar host/ }).every((button) => button.hasAttribute("disabled"))
    ).toBe(true);
    expect(adminService.ListHosts).not.toHaveBeenCalled();
  });

  it("keeps counts unknown when the initial controller sync fails", async () => {
    adminService.GetConfig.mockRejectedValue(new Error("Controller unreachable"));

    render(<App />);

    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(screen.getByText("— de — hosts disponíveis")).toBeTruthy();
    expect(getMetricValue("Hosts online")).toBe("—");
    expect(screen.getByRole("button", { name: "Adicionar host" }).hasAttribute("disabled")).toBe(true);
  });

  it("creates an enrollment when the host ID form is submitted with Enter", async () => {
    const user = userEvent.setup();
    adminService.CreateHostEnrollment.mockResolvedValue({
      code: "enroll-once-123",
      expiresAt: "2030-01-01T12:00:00.000Z",
    });

    render(<App />);

    await waitFor(() => {
      expect(getMetricValue("Hosts online")).toBe("0");
    });
    await user.click(screen.getAllByRole("button", { name: /Adicionar host/ })[0]);
    await user.type(screen.getByLabelText("ID único do host"), "host-001{Enter}");

    await waitFor(() => {
      expect(adminService.CreateHostEnrollment).toHaveBeenCalledWith("host-001", "");
    });
    expect(await screen.findByRole("textbox", { name: "Código de instalação" })).toHaveProperty(
      "value",
      "enroll-once-123"
    );
  });
});
