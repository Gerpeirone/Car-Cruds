import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { beforeEach, expect, it, vi } from "vitest";
import App from "../App";

// Reserva operativa: la referencia idempotente se conserva ante un resultado
// incierto y se descarta sólo ante un rechazo definitivo del servidor.
const storageKey = "carcruds.operator.booking.v1:operator-fixture";
const reservation = {
  id: "res-001",
  vehicleId: "auto-001",
  customerId: "cli-001",
  startsOn: "2030-01-10",
  endsOn: "2030-01-12",
  days: 2,
  dailyRateMinor: 1234500,
  totalMinor: 2469000,
  currency: "ARS",
  status: "RESERVED",
};
type Post = { key: string; body: unknown };
let posts: Post[] = [];
let outcomes: (() => Response)[] = [];
// El servidor sólo devuelve clientes activos que coinciden con la búsqueda.
const activeCustomers = [
  { id: "cli-001", name: "Persona ficticia", active: true, version: 1 },
  {
    id: "f3a9c2d4-5b6e-4c7d-8e9f-0a1b2c3d4e5f",
    name: "Lucía Registrada",
    active: true,
    version: 1,
  },
];
let customerQueries: string[] = [];

beforeEach(() => {
  posts = [];
  outcomes = [];
  customerQueries = [];
  vi.stubGlobal(
    "fetch",
    vi.fn(async (path: string, init: RequestInit = {}) => {
      if (path === "/v1/auth/me")
        return Response.json({ role: "admin", id: "operator-fixture" });
      if (path.startsWith("/v1/vehicles?"))
        return Response.json({ items: [], total: 0, page: 1, pageSize: 100 });
      if (path.startsWith("/v1/customers?")) {
        customerQueries.push(path);
        const q = new URL(path, "http://test").searchParams.get("q") ?? "";
        return Response.json({
          items: activeCustomers.filter(
            (c) =>
              c.id.includes(q) ||
              c.name.toLowerCase().includes(q.toLowerCase()),
          ),
          page: 1,
          pageSize: 50,
        });
      }
      if (path.startsWith("/v1/availability?"))
        return Response.json({
          vehicleId: "auto-001",
          available: true,
          days: 2,
          dailyRateMinor: 1234500,
          totalMinor: 2469000,
          currency: "ARS",
        });
      if (path === "/v1/reservations" && init.method === "POST") {
        const headers = init.headers as Record<string, string>;
        posts.push({
          key: headers["Idempotency-Key"],
          body: JSON.parse(String(init.body)),
        });
        const next = outcomes.shift();
        if (!next) throw new TypeError("respuesta perdida");
        return next();
      }
      if (path.startsWith("/v1/reservations/"))
        return Response.json(reservation);
      return Response.json({ code: "NOT_FOUND" }, { status: 404 });
    }),
  );
});

async function quoteAndConfirm() {
  const user = userEvent.setup();
  render(
    <MemoryRouter initialEntries={["/operador/reservas/nueva"]}>
      <App />
    </MemoryRouter>,
  );
  await user.type(await screen.findByLabelText("Cliente conductor"), "cli-001");
  await user.type(screen.getByLabelText("Vehículo"), "auto-001");
  fireEvent.change(screen.getByLabelText("Fecha de retiro"), {
    target: { value: "2030-01-10" },
  });
  fireEvent.change(screen.getByLabelText("Fecha de devolución"), {
    target: { value: "2030-01-12" },
  });
  await user.click(
    screen.getByRole("button", { name: "Consultar disponibilidad" }),
  );
  await user.click(
    await screen.findByRole("button", { name: "Confirmar reserva operativa" }),
  );
  return user;
}

const expectedBody = {
  vehicleId: "auto-001",
  customerId: "cli-001",
  startsOn: "2030-01-10",
  endsOn: "2030-01-12",
  expectedTotalMinor: 2469000,
};

const lost = (): Response => {
  throw new TypeError("respuesta perdida");
};
const unavailable = () =>
  Response.json({ code: "DEPENDENCY_UNAVAILABLE" }, { status: 503 });

it.each([
  ["sin respuesta", lost],
  ["con 503", unavailable],
])(
  "un resultado incierto (%s) conserva la clave y la recuperación la reutiliza",
  async (_name, first) => {
    outcomes.push(first, () => Response.json(reservation, { status: 201 }));
    const user = await quoteAndConfirm();
    const recover = await screen.findByRole("button", {
      name: "Recuperar reserva enviada",
    });
    expect(posts).toHaveLength(1);
    expect(posts[0].key).toMatch(/^[0-9a-f-]{36}$/);
    expect(posts[0].body).toEqual(expectedBody);
    expect(JSON.parse(sessionStorage.getItem(storageKey)!).key).toBe(
      posts[0].key,
    );
    expect(
      (screen.getByLabelText("Cliente conductor") as HTMLInputElement).disabled,
    ).toBe(true);
    expect(
      screen.queryByRole("button", { name: "Consultar disponibilidad" }),
    ).toBeNull();

    await user.click(recover);
    await waitFor(() => expect(sessionStorage.getItem(storageKey)).toBeNull());
    expect(posts).toHaveLength(2);
    expect(posts[1]).toEqual(posts[0]);
  },
);

it.each([
  [409, "VEHICLE_UNAVAILABLE", /Alguien se adelantó/],
  [422, "PRICE_CHANGED", /La tarifa cambió/],
])(
  "un rechazo definitivo %i descarta la clave y exige una nueva consulta",
  async (status, code, message) => {
    outcomes.push(() => Response.json({ code }, { status }));
    await quoteAndConfirm();
    await screen.findByText(message);
    expect(posts).toHaveLength(1);
    expect(sessionStorage.getItem(storageKey)).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Recuperar reserva enviada" }),
    ).toBeNull();
    expect(
      screen.queryByRole("button", { name: "Confirmar reserva operativa" }),
    ).toBeNull();
    expect(
      (screen.getByLabelText("Cliente conductor") as HTMLInputElement).disabled,
    ).toBe(false);
  },
);

it("una respuesta de otro cliente no se acepta y conserva la referencia", async () => {
  outcomes.push(() =>
    Response.json({ ...reservation, customerId: "cli-999" }, { status: 201 }),
  );
  await quoteAndConfirm();
  await screen.findByRole("button", { name: "Recuperar reserva enviada" });
  expect(posts).toHaveLength(1);
  expect(JSON.parse(sessionStorage.getItem(storageKey)!).key).toBe(
    posts[0].key,
  );
});

// Regresión: el formulario leía sólo la primera página de /v1/customers
// (50 perfiles ordenados por identificador) y los clientes recién registrados,
// con UUID, podían no aparecer. Ahora busca activos en el servidor.
it("busca en el servidor un cliente activo recién registrado y reserva con su CustomerID", async () => {
  outcomes.push(() =>
    Response.json(
      { ...reservation, customerId: activeCustomers[1].id },
      { status: 201 },
    ),
  );
  const user = userEvent.setup();
  render(
    <MemoryRouter initialEntries={["/operador/reservas/nueva"]}>
      <App />
    </MemoryRouter>,
  );
  const input = await screen.findByLabelText("Cliente conductor");
  await user.type(input, "lucía");
  await waitFor(() =>
    expect(customerQueries).toContain("/v1/customers?active=true&q=luc%C3%ADa"),
  );
  expect(customerQueries.every((q) => q.includes("active=true"))).toBe(true);
  await waitFor(() =>
    expect(
      document.querySelector(
        `#booking-customers option[value="${activeCustomers[1].id}"]`,
      )?.textContent,
    ).toBe("Lucía Registrada"),
  );
  // Elegir la sugerencia deja el identificador en el campo.
  fireEvent.change(input, { target: { value: activeCustomers[1].id } });
  await screen.findByText(
    `Cliente seleccionado: Lucía Registrada (${activeCustomers[1].id}).`,
  );
  await user.type(screen.getByLabelText("Vehículo"), "auto-001");
  fireEvent.change(screen.getByLabelText("Fecha de retiro"), {
    target: { value: "2030-01-10" },
  });
  fireEvent.change(screen.getByLabelText("Fecha de devolución"), {
    target: { value: "2030-01-12" },
  });
  await user.click(
    screen.getByRole("button", { name: "Consultar disponibilidad" }),
  );
  await user.click(
    await screen.findByRole("button", { name: "Confirmar reserva operativa" }),
  );
  await waitFor(() => expect(posts).toHaveLength(1));
  expect(posts[0].body).toEqual({
    ...expectedBody,
    customerId: activeCustomers[1].id,
  });
});

it("no consulta disponibilidad con un texto que no es un cliente activo", async () => {
  const user = userEvent.setup();
  render(
    <MemoryRouter initialEntries={["/operador/reservas/nueva"]}>
      <App />
    </MemoryRouter>,
  );
  await user.type(
    await screen.findByLabelText("Cliente conductor"),
    "inexistente",
  );
  await screen.findByText(
    "No hay clientes activos que coincidan con la búsqueda.",
  );
  await user.type(screen.getByLabelText("Vehículo"), "auto-001");
  fireEvent.change(screen.getByLabelText("Fecha de retiro"), {
    target: { value: "2030-01-10" },
  });
  fireEvent.change(screen.getByLabelText("Fecha de devolución"), {
    target: { value: "2030-01-12" },
  });
  await user.click(
    screen.getByRole("button", { name: "Consultar disponibilidad" }),
  );
  await screen.findByText(/Elegí un cliente activo de la lista de sugerencias/);
  expect(
    screen.queryByRole("button", { name: "Confirmar reserva operativa" }),
  ).toBeNull();
  expect(posts).toHaveLength(0);
});
