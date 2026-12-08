import assert from "node:assert/strict";
import fs from "node:fs";
import { randomUUID } from "node:crypto";
import { chromium } from "playwright-core";

const baseURL = process.env.ROLES_TEST_URL || "http://localhost:64592";
assert.ok(["localhost", "127.0.0.1"].includes(new URL(baseURL).hostname));
const browser = await chromium.launch({
  executablePath: process.env.BROWSER,
  headless: true,
});
const ctx = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
const page = await ctx.newPage();
page.setDefaultTimeout(15000);
const results = [];
const date = (offset) => {
  const local = new Intl.DateTimeFormat("en-CA", {
    timeZone: "America/Argentina/Buenos_Aires",
  }).format(new Date());
  const d = new Date(local + "T12:00:00Z");
  d.setUTCDate(d.getUTCDate() + offset);
  return d.toISOString().slice(0, 10);
};
async function login(email, key) {
  assert.ok(process.env[key], "Falta " + key);
  await page.goto("/iniciar-sesion");
  await page.getByLabel("Correo electrónico", { exact: true }).fill(email);
  await page.getByLabel("Contraseña", { exact: true }).fill(process.env[key]);
  await page
    .getByRole("button", { name: "Iniciar sesión", exact: true })
    .click();
  await page.waitForURL(/\/(operador|panel)$/);
  const me = await (await ctx.request.get("/v1/auth/me")).json();
  return me;
}
async function logout() {
  await page
    .getByRole("button", { name: "Cerrar sesión", exact: true })
    .click();
  await page
    .getByRole("heading", { name: "Encontrá tu próximo auto" })
    .waitFor();
}
async function response(method, path, action) {
  const [res] = await Promise.all([
    page.waitForResponse(
      (r) =>
        r.request().method() === method && new URL(r.url()).pathname === path,
    ),
    action(),
  ]);
  assert.ok(res.ok(), method + " " + path + " " + res.status());
  return res.json();
}
async function lost(path, action) {
  let committed;
  await page.route("**" + path, async (route) => {
    if (route.request().method() !== "POST") return route.continue();
    const res = await route.fetch({
      headers: {
        ...(await route.request().allHeaders()),
        "Sec-Fetch-Site": "same-origin",
      },
    });
    assert.equal(res.status(), 201);
    committed = await res.json();
    await route.abort();
  });
  await action();
  await page.getByText(/No pudimos completar la conexión/).waitFor();
  await page.unroute("**" + path);
  assert.ok(committed?.id);
  return committed;
}
async function record(name, fn) {
  const detail = await fn();
  results.push({ name, status: "PASS", detail });
  console.log("PASS " + name);
}
let vehicle, employee, admin, reservation, maintenance, driverId;
try {
  admin = await login("admin@example.test", "TEST_ADMIN_PASSWORD");
  const accounts = await (await ctx.request.get("/v1/admin/accounts")).json();
  driverId = accounts.items.find((a) => a.email === "cliente@example.test").id;
  await page.goto("/operador/flota/nuevo");
  for (const [label, value] of Object.entries({
    Marca: "Prueba recuperacion",
    Modelo: "Cuenta " + randomUUID().slice(0, 8),
    Patente:
      "RC" + String(Math.floor(Math.random() * 1000)).padStart(3, "0") + "UI",
    Año: "2024",
    Categoría: "sedan",
    "Tarifa diaria en pesos (ARS)": "11000",
  }))
    await page.getByLabel(label, { exact: true }).fill(value);
  vehicle = await response("POST", "/v1/vehicles", () =>
    page
      .getByRole("button", { name: "Registrar vehículo", exact: true })
      .click(),
  );
  await page.waitForURL("**/operador/flota/" + vehicle.vehicleId);
  await logout();
  employee = await login("empleado@example.test", "TEST_EMPLOYEE_PASSWORD");
  await record(
    "Reserva pendiente permanece vinculada a EMPLOYEE al cambiar a ADMIN",
    async () => {
      await page.goto("/operador/reservas/nueva");
      for (const [label, value] of Object.entries({
        "Cliente conductor": driverId,
        Vehículo: vehicle.vehicleId,
        "Fecha de retiro": date(40),
        "Fecha de devolución": date(42),
      }))
        await page.getByLabel(label, { exact: true }).fill(value);
      await page
        .getByRole("button", { name: "Consultar disponibilidad", exact: true })
        .click();
      reservation = await lost("/v1/reservations", () =>
        page
          .getByRole("button", {
            name: "Confirmar reserva operativa",
            exact: true,
          })
          .click(),
      );
      const key = "carcruds.operator.booking.v1:" + employee.id;
      const original = await page.evaluate(
        (k) => sessionStorage.getItem(k),
        key,
      );
      assert.ok(original);
      await logout();
      await login("admin@example.test", "TEST_ADMIN_PASSWORD");
      await page.goto("/operador/reservas/nueva");
      assert.equal(
        await page
          .getByRole("button", {
            name: "Recuperar reserva enviada",
            exact: true,
          })
          .count(),
        0,
      );
      assert.equal(
        await page
          .getByLabel("Cliente conductor", { exact: true })
          .inputValue(),
        "",
      );
      assert.equal(
        await page.evaluate((k) => sessionStorage.getItem(k), key),
        original,
      );
      return { owner: employee.id, reservationId: reservation.id };
    },
  );
  await record(
    "Mantenimiento pendiente de ADMIN no se recupera desde EMPLOYEE",
    async () => {
      await page.goto("/operador/mantenimiento");
      await page
        .getByLabel("Identificador del vehículo", { exact: true })
        .fill(vehicle.vehicleId);
      await page
        .getByLabel("Inicio del mantenimiento", { exact: true })
        .fill(date(50));
      await page
        .getByLabel("Fin del mantenimiento", { exact: true })
        .fill(date(51));
      maintenance = await lost("/v1/maintenance", () =>
        page
          .getByRole("button", { name: "Registrar mantenimiento", exact: true })
          .click(),
      );
      const key = "carcruds.operator.maintenance.v1:" + admin.id;
      const original = await page.evaluate(
        (k) => sessionStorage.getItem(k),
        key,
      );
      assert.ok(original);
      await logout();
      await login("empleado@example.test", "TEST_EMPLOYEE_PASSWORD");
      await page.goto("/operador/mantenimiento");
      assert.equal(
        await page
          .getByRole("button", { name: "Recuperar mantenimiento", exact: true })
          .count(),
        0,
      );
      assert.equal(
        await page
          .getByLabel("Identificador del vehículo", { exact: true })
          .inputValue(),
        "",
      );
      assert.equal(
        await page.evaluate((k) => sessionStorage.getItem(k), key),
        original,
      );
      return { owner: admin.id, maintenanceId: maintenance.id };
    },
  );
  await record(
    "EMPLOYEE recupera la reserva original después de volver a ingresar",
    async () => {
      await page.goto("/operador/reservas/nueva");
      const r = await response("POST", "/v1/reservations", () =>
        page
          .getByRole("button", {
            name: "Recuperar reserva enviada",
            exact: true,
          })
          .click(),
      );
      assert.equal(r.id, reservation.id);
      await page.waitForURL("**/operador/reservas?id=" + r.id);
      await page
        .getByRole("button", { name: "Cancelar reserva", exact: true })
        .click();
      const cancelled = await response(
        "DELETE",
        "/v1/reservations/" + r.id,
        () =>
          page
            .getByRole("dialog")
            .getByRole("button", { name: "Confirmar operación", exact: true })
            .click(),
      );
      assert.equal(cancelled.status, "CANCELLED");
      return { reservationId: r.id, status: cancelled.status };
    },
  );
  await record("API directa conserva prohibiciones de EMPLOYEE", async () => {
    for (const [method, path] of [
      ["POST", "/v1/vehicles"],
      ["PUT", "/v1/vehicles/" + vehicle.vehicleId],
      ["POST", "/v1/vehicles/reindex"],
      ["GET", "/v1/admin/accounts"],
      ["GET", "/v1/admin/employees"],
      ["GET", "/v1/employees/clinic/doctors"],
      ["GET", "/v1/employees/reports/memberships?period=2026-12"],
    ]) {
      const r = await ctx.request.fetch(path, {
        method,
        ...(method === "GET" ? {} : { data: {} }),
      });
      assert.equal(r.status(), 403, method + " " + path);
    }
    return { deniedOperations: 7 };
  });
  await logout();
  await login("admin@example.test", "TEST_ADMIN_PASSWORD");
  await record(
    "ADMIN recupera mantenimiento con el mismo ID y agenda persistida",
    async () => {
      await page.goto("/operador/mantenimiento");
      const m = await response("POST", "/v1/maintenance", () =>
        page
          .getByRole("button", { name: "Recuperar mantenimiento", exact: true })
          .click(),
      );
      assert.equal(m.id, maintenance.id);
      await page
        .getByRole("button", { name: "Consultar agenda", exact: true })
        .click();
      await page.getByText(new RegExp(m.id)).first().waitFor();
      return { maintenanceId: m.id };
    },
  );
  await record(
    "Gimnasio recibe versiones por HTTP y ADMIN consulta evidencia real persistida",
    async () => {
      assert.ok(
        process.env.TEST_GYM_TOKEN,
        "Falta el token técnico del emisor de laboratorio.",
      );
      await page.goto("/operador/personal/nuevo");
      const name = "Auditoria Gimnasio " + randomUUID().slice(0, 8);
      await page
        .getByLabel("Nombre administrativo", { exact: true })
        .fill(name);
      const staff = await response("POST", "/v1/employees", () =>
        page
          .getByRole("button", { name: "Registrar empleado", exact: true })
          .click(),
      );
      const period = new Intl.DateTimeFormat("en-CA", {
        timeZone: "America/Argentina/Buenos_Aires",
        year: "numeric",
        month: "2-digit",
      })
        .format(new Date())
        .slice(0, 7);
      const evidence = {
        employeeId: staff.employeeId,
        period,
        sourceReference: "lab-" + randomUUID(),
        version: 1,
        observedAt: new Date().toISOString(),
        member: true,
        used: false,
        costMinor: 10000,
        spendingMinor: 0,
        currency: "ARS",
      };
      assert.equal(
        (
          await ctx.request.post("/v1/employees/membership-evidence", {
            data: evidence,
          })
        ).status(),
        403,
      );
      const source = await browser.newContext({
        baseURL,
        extraHTTPHeaders: {
          Authorization: "Bearer " + process.env.TEST_GYM_TOKEN,
        },
      });
      for (const version of [1, 2]) {
        const payload = {
          ...evidence,
          version,
          used: version === 2,
          spendingMinor: version === 2 ? 5000 : 0,
        };
        const received = await source.request.post(
          "/v1/employees/membership-evidence",
          { data: payload },
        );
        assert.equal(received.status(), 200);
        assert.equal((await received.json()).applied, true);
      }
      const replay = await source.request.post(
        "/v1/employees/membership-evidence",
        { data: { ...evidence, version: 2, used: true, spendingMinor: 5000 } },
      );
      assert.equal(replay.status(), 200);
      assert.equal((await replay.json()).applied, false);
      await source.close();
      await page.goto(
        "/operador/gimnasio?period=" + period + "&empleado=" + staff.employeeId,
      );
      await page
        .getByRole("table", {
          name:
            "Historial de evidencia de " + staff.employeeId + " en " + period,
          exact: true,
        })
        .waitFor();
      const history = page.getByRole("table", {
        name: "Historial de evidencia de " + staff.employeeId + " en " + period,
        exact: true,
      });
      await history.getByRole("cell", { name: /^v1/ }).waitFor();
      await history.getByRole("cell", { name: /^v2/ }).waitFor();
      assert.ok(
        await history
          .getByText(evidence.sourceReference, { exact: true })
          .count(),
      );
      const saved = await (
        await ctx.request.get(
          "/v1/employees/" +
            staff.employeeId +
            "/membership-evidence?period=" +
            period,
        )
      ).json();
      assert.equal(saved.items.length, 2);
      await page.reload();
      await page
        .getByRole("table", {
          name:
            "Historial de evidencia de " + staff.employeeId + " en " + period,
          exact: true,
        })
        .waitFor();
      await page.goto("/operador/personal/" + staff.employeeId);
      await page
        .getByRole("button", { name: "Dar de baja", exact: true })
        .click();
      const retired = await response(
        "DELETE",
        "/v1/employees/" + staff.employeeId,
        () =>
          page
            .getByRole("dialog")
            .getByRole("button", { name: "Confirmar baja", exact: true })
            .click(),
      );
      assert.equal(retired.active, false);
      return {
        employeeId: staff.employeeId,
        period,
        versions: 2,
        duplicateApplied: false,
        source:
          "Emisor de laboratorio autenticado por el contrato existente; sin llamada al sistema externo del gimnasio",
      };
    },
  );
  await page.goto("/operador/flota/" + vehicle.vehicleId);
  await page
    .getByLabel("Disponible para nuevas reservas", { exact: true })
    .uncheck();
  const archived = await response(
    "PUT",
    "/v1/vehicles/" + vehicle.vehicleId,
    () =>
      page
        .getByRole("button", { name: "Guardar cambios", exact: true })
        .click(),
  );
  assert.equal(archived.active, false);
  await logout();
  const customer = await login(
    "cliente@example.test",
    "TEST_CUSTOMER_PASSWORD",
  );
  await record(
    "CUSTOMER queda fuera del panel y de las operaciones de gestión en API",
    async () => {
      await page.goto("/operador");
      await page
        .getByRole("heading", { name: "Acceso denegado", exact: true })
        .waitFor();
      for (const [method, path] of [
        ["POST", "/v1/vehicles"],
        ["PUT", "/v1/vehicles/" + vehicle.vehicleId],
        ["PUT", "/v1/customers/" + driverId],
        ["POST", "/v1/maintenance"],
        ["GET", "/v1/maintenance?vehicleId=" + vehicle.vehicleId],
        ["GET", "/v1/admin/accounts"],
        ["GET", "/v1/admin/employees"],
      ]) {
        const r = await ctx.request.fetch(path, {
          method,
          ...(method === "GET" ? {} : { data: {} }),
        });
        assert.equal(r.status(), 403, method + " " + path);
      }
      assert.equal(
        (await ctx.request.get("/v1/me/reservations")).status(),
        200,
      );
      return { accountId: customer.id, deniedOperations: 7 };
    },
  );
} finally {
  fs.mkdirSync("output", { recursive: true });
  fs.writeFileSync(
    "output/account-recovery-browser.json",
    JSON.stringify({ baseURL, at: new Date().toISOString(), results }, null, 2),
  );
  await browser.close();
}
