import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import App from "../App";

// Cambio de rol: se envía el rol esperado para no pisar un cambio concurrente,
// y el servidor protege al último administrador.
const account = {
  id: "acc-admin",
  firstName: "Ana",
  lastName: "Prueba",
  email: "ana@example.test",
  role: "admin",
};
let puts: unknown[] = [];
let reply: () => Response;

beforeEach(() => {
  puts = [];
  reply = () => Response.json({ ...account, role: "employee" });
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init: RequestInit = {}) => {
      if (path === "/v1/auth/me")
        return Response.json({ role: "admin", id: "operator-fixture" });
      if (path.startsWith("/v1/admin/accounts?"))
        return Response.json({ items: [account], page: 1, pageSize: 50 });
      if (path === "/v1/admin/accounts/acc-admin" && init.method === "PUT") {
        puts.push(JSON.parse(String(init.body)));
        return reply();
      }
      return Response.json({ code: "NOT_FOUND" }, { status: 404 });
    }),
  );
});

async function changeRole() {
  const user = userEvent.setup();
  render(
    <MemoryRouter initialEntries={["/operador/cuentas"]}>
      <App />
    </MemoryRouter>,
  );
  await user.selectOptions(
    await screen.findByLabelText("Rol de ana@example.test"),
    "employee",
  );
  await user.click(screen.getByRole("button", { name: "Guardar rol" }));
}

it("envía el rol esperado y confirma el cambio", async () => {
  await changeRole();
  await screen.findByText(/Rol actualizado para ana@example.test/);
  expect(puts).toEqual([{ role: "employee", expectedRole: "admin" }]);
});

it("informa que debe conservarse al menos un administrador", async () => {
  reply = () => Response.json({ code: "CONFLICT" }, { status: 409 });
  await changeRole();
  await screen.findByText("Debe conservarse al menos un administrador.");
  expect(puts).toHaveLength(1);
  expect(screen.queryByText(/Rol actualizado/)).toBeNull();
});
