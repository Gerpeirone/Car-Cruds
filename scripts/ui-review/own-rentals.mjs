// Real-browser integration against an isolated local stack.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { execFileSync } from "node:child_process";
import { chromium } from "playwright-core";

const base = new URL(process.env.ACCOUNT_TEST_URL || "https://localhost:18443");
assert.ok(
  base.protocol === "https:" &&
    ["localhost", "127.0.0.1"].includes(base.hostname),
);
const container = process.env.ACCOUNT_TEST_POSTGRES_CONTAINER;
assert.ok(
  container && process.env.BROWSER,
  "Definir navegador y PostgreSQL del laboratorio.",
);
const browser = await chromium.launch({
  executablePath: process.env.BROWSER,
  headless: true,
});
const contexts = [];
async function createAccount(role) {
  const context = await browser.newContext({
    baseURL: base.origin,
    ignoreHTTPSErrors: true,
  });
  contexts.push(context);
  const page = await context.newPage();
  await page.goto("/registro");
  const email = "rent-" + randomUUID() + "@example.test";
  const password = "Prueba segura #1 " + randomUUID();
  const dni = String(10000000 + Math.floor(Math.random() * 89999999));
  for (const [label, value] of Object.entries({
    Nombre: "Ana",
    Apellido: "Alquiler",
    DNI: dni,
    Teléfono: "3511234567",
    "Correo electrónico": email,
    Contraseña: password,
    "Confirmar contraseña": password,
  })) {
    await page.getByLabel(label, { exact: true }).fill(value);
  }
  await page.getByRole("button", { name: "Crear cuenta", exact: true }).click();
  await page.waitForURL("**/panel");
  const account = await (await context.request.get("/v1/auth/me")).json();
  assert.equal(account.role, "client");
  if (role !== "client") {
    assert.match(account.id, /^[a-f0-9-]{36}$/);
    assert.ok(["admin", "employee"].includes(role));
    execFileSync(
      "docker",
      [
        "exec",
        container,
        "psql",
        "-U",
        "postgres",
        "-d",
        "customers",
        "-c",
        "UPDATE customer_accounts SET role='" +
          role +
          "' WHERE id='" +
          account.id +
          "'",
      ],
      { stdio: "pipe" },
    );
    assert.equal(
      (await context.request.post("/v1/auth/refresh", { data: {} })).status(),
      200,
    );
    await page.reload();
    await page.waitForURL("**/operador");
    await page.getByRole("link", {name:"Alquilar", exact:true}).click();
  }
  return { context, page, id: account.id };
}
async function rent(user, offset) {
  const { page, context, id } = user;
  await page
    .getByRole("navigation", { name: "Cuenta" })
    .getByRole("link", { name: "Catálogo", exact: true })
    .click();
  await page
    .getByRole("link", { name: /^Alquilar / })
    .first()
    .click();
  const start = new Date();
  start.setUTCDate(start.getUTCDate() + offset);
  const end = new Date(start);
  end.setUTCDate(end.getUTCDate() + 2);
  await page
    .getByLabel("Fecha de retiro")
    .fill(start.toISOString().slice(0, 10));
  await page
    .getByLabel("Fecha de devolución")
    .fill(end.toISOString().slice(0, 10));
  await page.getByRole("button", { name: /Consultar disponibilidad/ }).click();
  await page.getByRole("button", { name: /Revisar mi reserva/ }).click();
  const responsePromise = page.waitForResponse(
    (r) =>
      new URL(r.url()).pathname === "/v1/me/reservations" &&
      r.request().method() === "POST",
  );
  await page.getByRole("button", { name: /Confirmar reserva/ }).click();
  const response = await responsePromise;
  assert.equal(response.status(), 201);
  const reservation = await response.json();
  assert.equal(reservation.customerId, id);
  const sent = response.request().postDataJSON();
  assert.equal(
    sent.customerId,
    undefined,
    "La interfaz debe omitir la identidad.",
  );
  const key = response.request().headers()["idempotency-key"];
  assert.ok(key);
  const replay = await context.request.post("/v1/me/reservations", {
    data: sent,
    headers: { "Idempotency-Key": key },
  });
  assert.equal(replay.status(), 201);
  assert.equal((await replay.json()).id, reservation.id);
  const overlap = await context.request.post("/v1/me/reservations", {
    data: sent,
    headers: { "Idempotency-Key": randomUUID() },
  });
  assert.equal(overlap.status(), 409);
  await page.waitForURL("**/cuenta/reservas/*");
  await page
    .getByRole("navigation", { name: "Cuenta" })
    .getByRole("link", { name: "Mis alquileres", exact: true })
    .click();
  const list = await (await context.request.get("/v1/me/reservations")).json();
  assert.ok(list.items.some((r) => r.id === reservation.id));
  assert.ok(list.items.every((r) => r.customerId === id));
  return { reservation, sent };
}
try {
  const visitor = await browser.newContext({
    baseURL: base.origin,
    ignoreHTTPSErrors: true,
  });
  contexts.push(visitor);
  assert.equal(
    (await visitor.request.post("/v1/me/reservations", { data: {} })).status(),
    401,
  );
  const guest = await visitor.newPage();
  await guest.goto("/cuenta/reservar");
  await guest.getByRole("heading", { name: "Bienvenido de nuevo" }).waitFor();

  const common = await createAccount("client");
  const first = await rent(common, 14);
  const admin = await createAccount("admin");
  const second = await rent(admin, 20);
  const employee = await createAccount("employee");
  const third = await rent(employee, 26);

  for (const user of [common]) {
    assert.equal(
      (
        await user.context.request.get(
          "/v1/me/reservations/" + second.reservation.id,
        )
      ).status(),
      404,
    );
    assert.equal(
      (
        await user.context.request.delete(
          "/v1/me/reservations/" + second.reservation.id,
        )
      ).status(),
      404,
    );
    assert.equal(
      (
        await user.context.request.post("/v1/me/reservations", {
          data: { ...first.sent, customerId: admin.id },
          headers: { "Idempotency-Key": randomUUID() },
        })
      ).status(),
      403,
    );
    assert.equal(
      (
        await user.context.request.post(
          "/v1/me/reservations/" + first.reservation.id + "/pickup",
          { data: {} },
        )
      ).status(),
      403,
    );
    assert.equal(
      (
        await user.context.request.post("/v1/maintenance", { data: {} })
      ).status(),
      403,
    );
  }
  assert.equal((await employee.context.request.get("/v1/reservations/" + first.reservation.id)).status(), 200);
  assert.equal((await employee.context.request.post("/v1/vehicles", {data:{}})).status(), 403);
  assert.equal((await employee.context.request.get("/v1/customers")).status(), 200);
  assert.equal((await employee.context.request.get("/v1/admin/employees")).status(), 403);
  // Own operations remain scoped even for administrators.
  assert.equal(
    (
      await admin.context.request.get(
        "/v1/me/reservations/" + first.reservation.id,
      )
    ).status(),
    404,
  );
  assert.equal(
    (
      await admin.context.request.post("/v1/me/reservations", {
        data: { ...first.sent, customerId: common.id },
        headers: { "Idempotency-Key": randomUUID() },
      })
    ).status(),
    403,
  );
  // Administrative reads retain the original endpoint and permissions.
  assert.equal(
    (
      await admin.context.request.get(
        "/v1/reservations/" + first.reservation.id,
      )
    ).status(),
    200,
  );
  for (const [user, result] of [
    [common, first],
    [admin, second],
    [employee, third],
  ]) {
    assert.equal(
      (
        await user.context.request.delete(
          "/v1/me/reservations/" + result.reservation.id,
        )
      ).status(),
      200,
    );
  }
  console.log(
    "PASS: visitante bloqueado, registro y alquiler client/admin/employee, identidad JWT, listado propio, idempotencia, superposición, aislamiento y permisos administrativos.",
  );
} finally {
  await browser.close();
}
