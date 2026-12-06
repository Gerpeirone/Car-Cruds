// End-to-end role check. Passwords come only from the local process environment.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { chromium } from "playwright-core";

const baseURL = process.env.ROLES_TEST_URL || "http://localhost:64592";
assert.ok(["localhost", "127.0.0.1"].includes(new URL(baseURL).hostname));
const browser = await chromium.launch({
  executablePath: process.env.BROWSER,
  headless: true,
});
const users = [];
const date = (offset) => {
  const value = new Date();
  value.setUTCDate(value.getUTCDate() + offset);
  return value.toISOString().slice(0, 10);
};
try {
  for (const [role, email, key] of [
    ["admin", "admin@example.test", "TEST_ADMIN_PASSWORD"],
    ["employee", "empleado@example.test", "TEST_EMPLOYEE_PASSWORD"],
    ["client", "cliente@example.test", "TEST_CUSTOMER_PASSWORD"],
  ]) {
    assert.ok(process.env[key], "Falta " + key);
    const context = await browser.newContext({
      baseURL,
      ignoreHTTPSErrors: true,
    });
    const page = await context.newPage();
    await page.goto("/iniciar-sesion");
    await page.getByLabel("Correo electrónico", { exact: true }).fill(email);
    await page.getByLabel("Contraseña", { exact: true }).fill(process.env[key]);
    await page
      .getByRole("button", { name: "Iniciar sesión", exact: true })
      .click();
    await page.waitForURL(role === "client" ? "**/panel" : "**/operador");
    const me = await (await context.request.get("/v1/auth/me")).json();
    assert.equal(me.role, role);
    const user = { role, context, page, id: me.id };
    users.push(user);
    if (role !== "client") {
      const nav = page.getByRole("navigation", {
        name: "Navegación del operador",
      });
      for (const name of [
        "Resumen",
        "Flota",
        "Clientes",
        "Reservas",
        "Mantenimiento",
      ])
        await nav.getByRole("link", { name, exact: true }).waitFor();
      assert.equal(
        await nav.getByRole("link", { name: "Hospital", exact: true }).count(),
        role === "admin" ? 1 : 0,
      );
      assert.equal(
        await nav.getByRole("link", { name: "Gimnasio", exact: true }).count(),
        role === "admin" ? 1 : 0,
      );
      await page.reload();
      await nav.waitFor();
      for (const path of [
        "/operador/flota",
        "/operador/clientes",
        "/operador/reservas",
        "/operador/mantenimiento",
        ...(role === "admin"
          ? ["/operador/personal", "/operador/hospital", "/operador/gimnasio"]
          : []),
      ]) {
        await page.goto(path);
        await page.locator("main h1").waitFor();
        assert.equal(
          await page.getByLabel("Credencial del operador").count(),
          0,
        );
      }
    }
    if (role !== "admin") {
      for (const path of [
        "/v1/vehicles",
        "/v1/vehicles/not-owned",
        "/v1/vehicles/reindex",
      ]) {
        const resp = await context.request.fetch(path, {
          method: path.endsWith("not-owned") ? "PUT" : "POST",
          data: {},
        });
        assert.equal(resp.status(), 403, path);
      }
      assert.equal((await context.request.get("/v1/admin/employees")).status(),403);
      assert.equal((await context.request.get("/v1/admin/accounts")).status(),403);
      assert.equal((await context.request.put("/v1/admin/accounts/not-owned",{data:{role:"admin",expectedRole:role}})).status(),403);

      await page.goto(
        role === "client" ? "/operador" : "/operador/flota/nuevo",
      );
      await page.getByRole("heading", { name: "Acceso denegado" }).waitFor();
    }
    assert.equal(
      (await context.request.get("/v1/customers")).status(),
      role === "client" ? 403 : 200,
    );
    if(role==="client") {
      assert.equal((await context.request.put("/v1/customers/"+me.id,{data:{name:"Cambio",active:true,licenseValidUntil:"2030-01-01",version:1}})).status(),403);
      assert.equal((await context.request.get("/v1/maintenance?vehicleId=auto-001")).status(),403);
    }
    await page.goto("/catalogo");
    await page
      .getByRole("link", { name: /^Alquilar / })
      .first()
      .click();
    await page.getByLabel("Fecha de retiro").fill(date(70 + users.length * 4));
    await page
      .getByLabel("Fecha de devolución")
      .fill(date(72 + users.length * 4));
    await page
      .getByRole("button", { name: /Consultar disponibilidad/ })
      .click();
    await page.getByRole("button", { name: /Revisar mi reserva/ }).click();
    const [response] = await Promise.all([
      page.waitForResponse(
        (r) =>
          new URL(r.url()).pathname === "/v1/me/reservations" &&
          r.request().method() === "POST",
      ),
      page.getByRole("button", { name: /Confirmar reserva/ }).click(),
    ]);
    assert.equal(response.status(), 201);
    const reservation = await response.json();
    assert.equal(reservation.customerId, user.id);
    user.reservation = reservation;
    await page.waitForURL("**/cuenta/reservas/" + reservation.id);
    console.log(role + ": sesión, navegación, permisos y alquiler personal OK");
  }
  for (const user of users) {
    const other = users.find((value) => value !== user);
    assert.equal(
      (
        await user.context.request.get(
          "/v1/me/reservations/" + other.reservation.id,
        )
      ).status(),
      404,
    );
    assert.equal(
      (
        await user.context.request.post(
          "/v1/me/reservations/" + user.reservation.id + "/pickup",
          { data: {} },
        )
      ).status(),
      403,
    );
    await user.page
      .getByRole("button", { name: "Cancelar reserva", exact: true })
      .click();
    const [cancel] = await Promise.all([
      user.page.waitForResponse((r) => r.request().method() === "DELETE"),
      user.page
        .getByRole("button", { name: "Sí, cancelar", exact: true })
        .click(),
    ]);
    assert.equal(cancel.status(), 200);
    assert.equal((await cancel.json()).status, "CANCELLED");
  }
  const employee = users.find((u) => u.role === "employee");
  const admin = users.find((u) => u.role === "admin");
  const client = users.find((u) => u.role === "client");
  assert.equal(
    (
      await employee.context.request.get(
        "/v1/reservations/" + client.reservation.id,
      )
    ).status(),
    200,
  );
  // A dedicated fixture avoids disturbing existing reservations and maintenance.
  const vehicleId = "roles-" + randomUUID();
  const vehicle = {
    vehicleId,
    plate:
      "RT" + String(Math.floor(Math.random() * 1000)).padStart(3, "0") + "UI",
    year: 2024,
    brand: "Prueba",
    model: "Roles",
    category: "sedan",
    transmission: "manual",
    seats: 5,
    dailyRateMinor: 1000000,
    currency: "ARS",
  };
  assert.equal(
    (
      await admin.context.request.post("/v1/vehicles", { data: vehicle })
    ).status(),
    201,
  );
  const reserve = await employee.context.request.post("/v1/reservations", {
    headers: { "Idempotency-Key": randomUUID() },
    data: {
      vehicleId,
      customerId: client.id,
      startsOn: date(0),
      endsOn: date(2),
      expectedTotalMinor: 2000000,
    },
  });
  assert.equal(reserve.status(), 201);
  const r = await reserve.json();
  await employee.page.goto("/operador/reservas?id=" + r.id);
  await employee.page
    .getByRole("button", { name: "Registrar retiro", exact: true })
    .click();
  await employee.page
    .getByRole("dialog")
    .getByRole("button", { name: /Confirmar/ })
    .click();
  await employee.page
    .getByText("Retiro registrado. El alquiler está en curso.", { exact: true })
    .waitFor();
  await employee.page
    .getByRole("button", { name: "Registrar devolución", exact: true })
    .click();
  await employee.page
    .getByRole("dialog")
    .getByRole("button", { name: /Confirmar/ })
    .click();
  await employee.page
    .getByText("Devolución registrada.", { exact: false })
    .waitFor();
  assert.equal(
    (
      await employee.context.request.post("/v1/maintenance", {
        data: { vehicleId, startsOn: date(5), endsOn: date(6) },
      })
    ).status(),
    201,
  );
  const current = await (
    await admin.context.request.get("/v1/vehicles/" + vehicleId)
  ).json();
  assert.equal(
    (
      await admin.context.request.put("/v1/vehicles/" + vehicleId, {
        data: { ...vehicle, active: false, version: current.version },
      })
    ).status(),
    200,
  );
  await employee.page
    .getByRole("button", { name: "Cerrar sesión", exact: true })
    .click();
  await employee.page
    .getByRole("heading", { name: "Encontrá tu próximo auto" })
    .waitFor();
  assert.equal(
    (await employee.context.request.get("/v1/auth/me")).status(),
    401,
  );
  console.log(
    "PASS: operación del empleado, aislamiento personal, flota protegida, cierre de sesión e integraciones conservadas",
  );
} finally {
  await browser.close();
}
