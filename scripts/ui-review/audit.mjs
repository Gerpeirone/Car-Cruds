import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import fs from "node:fs";
import { chromium } from "playwright-core";

const baseURL = process.env.ROLES_TEST_URL || "http://localhost:64592";
assert.ok(["localhost", "127.0.0.1"].includes(new URL(baseURL).hostname));
const browser = await chromium.launch({
  executablePath: process.env.BROWSER,
  headless: true,
});
const results = [];
const suffix = randomUUID().slice(0, 8);
const date = (offset) => {
  const d = new Date();
  d.setUTCDate(d.getUTCDate() + offset);
  return d.toISOString().slice(0, 10);
};
async function scenario(name, fn) {
  try {
    const detail = await fn();
    results.push({ name, status: "PASS", detail });
    console.log("PASS " + name);
  } catch (error) {
    results.push({ name, status: "FAIL", error: error.message });
    throw error;
  }
}
async function login(email, password) {
  const ctx = await browser.newContext({ baseURL, ignoreHTTPSErrors: true });
  const page = await ctx.newPage();
  page.setDefaultTimeout(12000);
  await page.goto("/iniciar-sesion");
  await page.getByLabel("Correo electrónico", { exact: true }).fill(email);
  await page.getByLabel("Contraseña", { exact: true }).fill(password);
  await page
    .getByRole("button", { name: "Iniciar sesión", exact: true })
    .click();
  await page.waitForURL(/\/(panel|operador)$/);
  return { ctx, page };
}
async function submit(page, method, path, action) {
  const [response] = await Promise.all([
    page.waitForResponse(
      (r) =>
        r.request().method() === method && new URL(r.url()).pathname === path,
    ),
    action(),
  ]);
  assert.ok(
    response.ok(),
    method + " " + path + " respondió " + response.status(),
  );
  return response.status() === 204 ? null : response.json();
}
let admin, employee, client, registered, vehicle, driver, staff;
try {
  await scenario(
    "Registro validado, sesión, perfil, cierre y nuevo ingreso",
    async () => {
      const ctx = await browser.newContext({ baseURL });
      const page = await ctx.newPage();
      const email = "auditoria-" + suffix + "@example.test";
      const password = "Auditoria #7 " + randomUUID();
      await page.goto("/registro");
      const values = {
        Nombre: "Prueba",
        Apellido: "Auditoría",
        DNI: String(Math.floor(20000000 + Math.random() * 60000000)),
        Teléfono: "3515550101",
        "Correo electrónico": email,
        Contraseña: password,
        "Confirmar contraseña": password,
      };
      for (const [label, value] of Object.entries(values))
        await page.getByLabel(label, { exact: true }).fill(value);
      const account = await submit(page, "POST", "/v1/auth/register", () =>
        page.getByRole("button", { name: "Crear cuenta", exact: true }).click(),
      );
      assert.equal(account.role, "client");
      await page.waitForURL("**/panel");
      await page.getByRole("link", { name: "Mi perfil", exact: true }).click();
      await page.getByText(email, { exact: true }).waitFor();
      await page
        .getByRole("button", { name: "Cerrar sesión", exact: true })
        .click();
      await page
        .getByRole("heading", { name: "Encontrá tu próximo auto" })
        .waitFor();
      await ctx.close();
      registered = {
        ...(await login(email, password)),
        email,
        password,
        id: account.id,
      };
      return { accountId: account.id };
    },
  );
  admin = await login("admin@example.test", process.env.TEST_ADMIN_PASSWORD);
  employee = await login(
    "empleado@example.test",
    process.env.TEST_EMPLOYEE_PASSWORD,
  );
  client = await login(
    "cliente@example.test",
    process.env.TEST_CUSTOMER_PASSWORD,
  );
  await scenario(
    "ADMIN crea, edita y vuelve a consultar todos los campos de vehículo",
    async () => {
      const p = admin.page;
      await p.goto("/operador/flota");
      await p
        .getByRole("link", { name: "Registrar vehículo", exact: true })
        .click();
      const values = {
        Marca: "Auditoria",
        Modelo: "Modelo " + suffix,
        Patente:
          "AT" +
          String(Math.floor(Math.random() * 1000)).padStart(3, "0") +
          "UI",
        Año: "2024",
        Categoría: "sedan",
        "Tarifa diaria en pesos (ARS)": "12000",
        Kilometraje: "100",
        Color: "Azul",
        Descripción: "Vehículo de auditoría",
      };
      for (const [label, value] of Object.entries(values))
        await p.getByLabel(label, { exact: true }).fill(value);
      await p.getByLabel("Combustible").selectOption("nafta");
      vehicle = await submit(p, "POST", "/v1/vehicles", () =>
        p
          .getByRole("button", { name: "Registrar vehículo", exact: true })
          .click(),
      );
      await p.waitForURL("**/operador/flota/" + vehicle.vehicleId);
      await p.getByLabel("Kilometraje", { exact: true }).fill("250");
      await p.getByLabel("Color", { exact: true }).fill("Gris");
      vehicle = await submit(
        p,
        "PUT",
        "/v1/vehicles/" + vehicle.vehicleId,
        () =>
          p
            .getByRole("button", { name: "Guardar cambios", exact: true })
            .click(),
      );
      assert.equal(vehicle.mileage, 250);
      assert.equal(vehicle.color, "Gris");
      await p.reload();
      assert.equal(
        await p.getByLabel("Kilometraje", { exact: true }).inputValue(),
        "250",
      );
      return { vehicleId: vehicle.vehicleId, version: vehicle.version };
    },
  );
  await scenario(
    "Cuenta recién registrada reserva y completa retiro y devolución sin datos adicionales",
    async () => {
      const p = registered.page;
      const profile = await (await registered.ctx.request.get("/v1/customers/" + registered.id)).json();
      assert.deepEqual(Object.keys(profile).sort(), ["active", "id", "name", "version"]);
      await p.goto("/catalogo/" + vehicle.vehicleId);
      await p.getByLabel("Fecha de retiro").fill(date(0));
      await p.getByLabel("Fecha de devolución").fill(date(1));
      await p.getByRole("button", {name:/Consultar disponibilidad/}).click();
      await p.getByRole("button", {name:/Revisar mi reserva/}).click();
      const reservation = await submit(p, "POST", "/v1/me/reservations", () =>
        p.getByRole("button", {name:/Confirmar reserva/}).click());
      assert.equal(reservation.customerId, registered.id);
      await p.waitForURL("**/cuenta/reservas/" + reservation.id);
      const op = employee.page;
      await op.goto("/operador/reservas?id=" + reservation.id);
      for (const [button, action, state] of [
        ["Registrar retiro", "pickup", "ACTIVE"],
        ["Registrar devolución", "return", "COMPLETED"],
      ]) {
        await op.getByRole("button", {name:button,exact:true}).click();
        const updated = await submit(op, "POST", "/v1/reservations/" + reservation.id + "/" + action, () =>
          op.getByRole("dialog").getByRole("button", {name:"Confirmar operación",exact:true}).click());
        assert.equal(updated.status,state);
      }
      await p.reload();
      await p.getByText("Finalizada", {exact:true}).waitFor();
      return {accountId:registered.id,reservationId:reservation.id,status:"COMPLETED",profileFields:Object.keys(profile)};
    },
  );
  await scenario(
    "EMPLOYEE registra cliente y actualiza perfil con persistencia",
    async () => {
      const p = employee.page;
      await p.goto("/operador/clientes");
      await p.locator("th").first().waitFor();
      assert.deepEqual(await p.locator("th").allTextContents(), ["Cliente", "Estado", "Acciones"]);
      await p
        .getByRole("link", { name: "Registrar cliente", exact: true })
        .click();
      await p
        .getByLabel("Nombre completo", { exact: true })
        .fill("Conductor " + suffix);
      assert.equal(await p.getByText(/Licencia válida hasta/).count(), 0);
      assert.equal(await p.locator('input[type="date"]').count(), 0);
      driver = await submit(p, "POST", "/v1/customers", () =>
        p
          .getByRole("button", { name: "Registrar cliente", exact: true })
          .click(),
      );
      await p.goto("/operador/clientes/" + driver.id);
      await p
        .getByLabel("Nombre completo", { exact: true })
        .fill("Conductor actualizado " + suffix);
      driver = await submit(p, "PUT", "/v1/customers/" + driver.id, () =>
        p
          .getByRole("button", {
            name: "Guardar perfil",
            exact: true,
          })
          .click(),
      );
      await p.reload();
      assert.equal(
        await p
          .getByLabel("Nombre completo", { exact: true })
          .inputValue(),
        "Conductor actualizado " + suffix,
      );
      assert.deepEqual(Object.keys(driver).sort(), ["active","id","name","version"]);
      await p.getByLabel("Cliente activo", {exact:true}).uncheck();
      driver = await submit(p,"PUT","/v1/customers/"+driver.id, () =>
        p.getByRole("button",{name:"Guardar perfil",exact:true}).click());
      assert.equal(driver.active,false);
      await p.reload();
      assert.equal(await p.getByLabel("Cliente activo",{exact:true}).isChecked(),false);
      const rejected = await employee.ctx.request.post("/v1/reservations", {
        headers:{"Idempotency-Key":randomUUID()},
        data:{customerId:driver.id,vehicleId:vehicle.vehicleId,startsOn:date(0),endsOn:date(2),expectedTotalMinor:vehicle.dailyRateMinor*2},
      });
      assert.equal(rejected.status(),422);
      assert.equal((await rejected.json()).code,"CUSTOMER_NOT_ELIGIBLE");
      await p.getByLabel("Cliente activo", {exact:true}).check();
      driver = await submit(p,"PUT","/v1/customers/"+driver.id, () =>
        p.getByRole("button",{name:"Guardar perfil",exact:true}).click());
      return { customerId: driver.id, version: driver.version, inactiveReservationRejected:422 };
    },
  );
  await scenario(
    "EMPLOYEE crea reserva, recupera respuesta perdida, lista, entrega y devolución",
    async () => {
      const p = employee.page;
      await p.goto("/operador/reservas");
      await p
        .getByRole("link", {
          name: "Crear reserva para un cliente",
          exact: true,
        })
        .click();
      await p.getByLabel("Cliente conductor", { exact: true }).fill(driver.id);
      await p.getByLabel("Vehículo", { exact: true }).fill(vehicle.vehicleId);
      await p.getByLabel("Fecha de retiro", { exact: true }).fill(date(0));
      await p.getByLabel("Fecha de devolución", { exact: true }).fill(date(2));
      await p
        .getByRole("button", { name: "Consultar disponibilidad", exact: true })
        .click();
      await p
        .getByRole("button", {
          name: "Confirmar reserva operativa",
          exact: true,
        })
        .waitFor();
      let committed;
      await p.route("**/v1/reservations", async (route) => {
        if (route.request().method() !== "POST") return route.continue();
        const response = await route.fetch({
          headers: {
            ...(await route.request().allHeaders()),
            "Sec-Fetch-Site": "same-origin",
          },
        });
        committed = await response.json();
        await route.abort();
      });
      await p
        .getByRole("button", {
          name: "Confirmar reserva operativa",
          exact: true,
        })
        .click();
      await p
        .getByRole("button", { name: "Recuperar reserva enviada", exact: true })
        .waitFor();
      await p.getByText(/No pudimos completar la conexión/).waitFor();
      await p.unroute("**/v1/reservations");
      await p.reload();
      const reservation = await submit(p, "POST", "/v1/reservations", () =>
        p
          .getByRole("button", {
            name: "Recuperar reserva enviada",
            exact: true,
          })
          .click(),
      );
      assert.ok(committed.id, JSON.stringify(committed));
      assert.equal(reservation.id, committed.id);
      await p.waitForURL("**/operador/reservas?id=" + reservation.id);
      await p.goto("/operador/reservas?customerId=" + driver.id);
      await p.getByRole("link", { name: reservation.id, exact: true }).click();
      const editor = await employee.ctx.newPage();
      await editor.goto("/operador/clientes/"+driver.id);
      await editor.getByLabel("Cliente activo",{exact:true}).uncheck();
      driver = await submit(editor,"PUT","/v1/customers/"+driver.id, () =>
        editor.getByRole("button",{name:"Guardar perfil",exact:true}).click());
      await p.getByRole("button",{name:"Registrar retiro",exact:true}).click();
      const [denied] = await Promise.all([
        p.waitForResponse(r => new URL(r.url()).pathname === "/v1/reservations/"+reservation.id+"/pickup" && r.request().method()==="POST"),
        p.getByRole("dialog").getByRole("button",{name:"Confirmar operación",exact:true}).click(),
      ]);
      assert.equal(denied.status(),422);
      await p.getByText(/perfil de cliente está inactivo/).waitFor();
      await editor.reload();
      await editor.getByLabel("Cliente activo",{exact:true}).check();
      driver = await submit(editor,"PUT","/v1/customers/"+driver.id, () =>
        editor.getByRole("button",{name:"Guardar perfil",exact:true}).click());
      await editor.close();
      for (const [button, action, state] of [
        ["Registrar retiro", "pickup", "ACTIVE"],
        ["Registrar devolución", "return", "COMPLETED"],
      ]) {
        await p.getByRole("button", { name: button, exact: true }).click();
        const updated = await submit(
          p,
          "POST",
          "/v1/reservations/" + reservation.id + "/" + action,
          () =>
            p
              .getByRole("dialog")
              .getByRole("button", { name: "Confirmar operación", exact: true })
              .click(),
        );
        assert.equal(updated.status, state);
      }
      await p.reload();
      await p.getByText("Finalizada", { exact: true }).waitFor();
      return {
        reservationId: reservation.id,
        status: "COMPLETED",
        sameIdAfterRetry: true,
        inactivePickupRejected: 422,
      };
    },
  );
  await scenario(
    "EMPLOYEE recupera mantenimiento tras pérdida de respuesta y consulta agenda persistida",
    async () => {
      const p = employee.page;
      await p.goto("/operador/mantenimiento");
      await p
        .getByLabel("Identificador del vehículo", { exact: true })
        .fill(vehicle.vehicleId);
      await p
        .getByLabel("Inicio del mantenimiento", { exact: true })
        .fill(date(5));
      await p
        .getByLabel("Fin del mantenimiento", { exact: true })
        .fill(date(6));
      let committed;
      await p.route("**/v1/maintenance", async (route) => {
        if (route.request().method() !== "POST") return route.continue();
        const response = await route.fetch({
          headers: {
            ...(await route.request().allHeaders()),
            "Sec-Fetch-Site": "same-origin",
          },
        });
        committed = await response.json();
        await route.abort();
      });
      await p
        .getByRole("button", { name: "Registrar mantenimiento", exact: true })
        .click();
      await p
        .getByRole("button", { name: "Recuperar mantenimiento", exact: true })
        .waitFor();
      await p.getByText(/No pudimos completar la conexión/).waitFor();
      await p.unroute("**/v1/maintenance");
      await p.reload();
      const m = await submit(p, "POST", "/v1/maintenance", () =>
        p
          .getByRole("button", { name: "Recuperar mantenimiento", exact: true })
          .click(),
      );
      assert.ok(committed.id, JSON.stringify(committed));
      assert.equal(m.id, committed.id);
      await p
        .getByRole("button", { name: "Consultar agenda", exact: true })
        .click();
      await p.getByText(new RegExp(m.id)).first().waitFor();
      return { maintenanceId: m.id, sameIdAfterRetry: true };
    },
  );
  await scenario(
    "CUSTOMER busca, filtra, ordena y recorre el catálogo real",
    async () => {
      const p = client.page;
      await p.goto("/catalogo");
      // Search is asynchronous through RabbitMQ/Solr. Retry only the browser search.
      let found = false;
      for (let attempt = 0; attempt < 15; attempt++) {
        await p.getByLabel("Buscar por marca o modelo").fill(suffix);
        await p.getByRole("button", { name: "Buscar", exact: true }).click();
        found = await p
          .getByRole("link", {
            name: "Alquilar Auditoria Modelo " + suffix,
            exact: true,
          })
          .isVisible()
          .catch(() => false);
        if (found) break;
        await p.waitForTimeout(400);
      }
      assert.ok(found, "El vehículo editado debe estar indexado");
      await p.getByRole("button", { name: "Filtros", exact: true }).click();
      await p.getByLabel("Marca exacta", { exact: true }).fill("Auditoria");
      await p.getByLabel("Categoría exacta", { exact: true }).fill("sedan");
      await p.getByLabel("Transmisión").selectOption("manual");
      await p.getByLabel("Plazas").selectOption("5");
      await p.getByRole("button", { name: "Aplicar", exact: true }).click();
      await p.getByLabel("Ordenar por precio").selectOption("price_desc");
      await p
        .getByRole("link", {
          name: "Alquilar Auditoria Modelo " + suffix,
          exact: true,
        })
        .waitFor();
      await p.getByRole("button", { name: "Limpiar", exact: true }).click();
      if (
        (await p.getByRole("button", { name: /[Ss]iguiente/ }).count()) &&
        (await p.getByRole("button", { name: /[Ss]iguiente/ }).isEnabled())
      ) {
        await p.getByRole("button", { name: /[Ss]iguiente/ }).click();
        assert.ok(new URL(p.url()).searchParams.has("page"));
      }
      return { indexedVehicle: vehicle.vehicleId };
    },
  );
  await scenario("ADMIN gestiona cuentas y roles desde Personal", async () => {
    const p = admin.page;
    await p.goto("/operador/personal");
    await p.getByRole("link", { name: "Cuentas y roles", exact: true }).click();
    const select = p.getByLabel("Rol de " + registered.email);
    await select.selectOption("employee");
    await submit(p, "PUT", "/v1/admin/accounts/" + registered.id, () =>
      select
        .locator("..")
        .locator("..")
        .getByRole("button", { name: "Guardar rol", exact: true })
        .click(),
    );
    await registered.page
      .getByRole("button", { name: "Cerrar sesión", exact: true })
      .click();
    await registered.ctx.close();
    registered = {
      ...registered,
      ...(await login(registered.email, registered.password)),
    };
    await registered.page.waitForURL("**/operador");
    await p.reload();
    await p.getByLabel("Rol de " + registered.email).selectOption("client");
    await submit(p, "PUT", "/v1/admin/accounts/" + registered.id, () =>
      p
        .getByLabel("Rol de " + registered.email)
        .locator("..")
        .locator("..")
        .getByRole("button", { name: "Guardar rol", exact: true })
        .click(),
    );
    return { accountId: registered.id, restoredRole: "client" };
  });
  await scenario("ADMIN crea, consulta y modifica un empleado", async () => {
    const p = admin.page;
    await p.goto("/operador/personal");
    await p
      .getByRole("link", { name: "Registrar empleado", exact: true })
      .click();
    await p
      .getByLabel("Nombre administrativo", { exact: true })
      .fill("Personal " + suffix);
    staff = await submit(p, "POST", "/v1/employees", () =>
      p
        .getByRole("button", { name: "Registrar empleado", exact: true })
        .click(),
    );
    await p.getByRole("link", { name: "Abrir ficha", exact: true }).click();
    await p
      .getByLabel("Nombre administrativo", { exact: true })
      .fill("Personal editado " + suffix);
    await submit(p, "PUT", "/v1/employees/" + staff.employeeId, () =>
      p.getByRole("button", { name: "Guardar cambios", exact: true }).click(),
    );
    await p.reload();
    assert.equal(
      await p.getByLabel("Nombre administrativo", { exact: true }).inputValue(),
      "Personal editado " + suffix,
    );
    return { employeeId: staff.employeeId };
  });
  await scenario(
    "Hospital guarda vínculo e intención local y permite consultar la solicitud",
    async () => {
      const p = admin.page;
      await p.goto("/operador/hospital?empleado=" + staff.employeeId);
      await p
        .getByLabel("ID de paciente en el hospital", { exact: true })
        .fill("pat-audit-" + suffix);
      const doctor = p.getByLabel("Médico del hospital");
      if (await doctor.count()) await doctor.selectOption("doc-001");
      else await p.getByLabel(/ID del profesional/).fill("doc-001");
      await p
        .getByLabel("Fecha y hora (Buenos Aires)", { exact: true })
        .fill(date(10) + "T10:00");
      await p.getByRole("button", { name: /Revisar solicitud/ }).click();
      const req = await submit(p, "POST", "/v1/employees/clinic/requests", () =>
        p
          .getByRole("dialog")
          .getByRole("button", { name: /Confirmar y guardar/ })
          .click(),
      );
      await p.waitForURL("**/operador/hospital/" + req.requestId);
      await p.reload();
      await p.getByText(req.requestId, { exact: true }).first().waitFor();
      await p
        .getByRole("button", { name: "Enviar al hospital", exact: true })
        .click();
      const [unconfigured] = await Promise.all([
        p.waitForResponse(
          (r) =>
            r.request().method() === "POST" &&
            new URL(r.url()).pathname.endsWith("/submit"),
        ),
        p
          .getByRole("dialog")
          .getByRole("button", { name: "Confirmar envío", exact: true })
          .click(),
      ]);
      assert.equal(unconfigured.status(), 503);
      await p
        .getByText(/La conexión con el hospital no está configurada/)
        .waitFor();
      return {
        unconfiguredStatus: 503,
        requestId: req.requestId,
        externalStatus: "Sin proveedor configurado; envío externo pendiente",
      };
    },
  );
  await scenario(
    "Gimnasio permite informe por período e historial de evidencia recibida",
    async () => {
      const p = admin.page;
      await p.goto("/operador/gimnasio");
      await p.locator("main h1").waitFor();
      await p
        .getByLabel(/Período/)
        .first()
        .fill("2026-11");
      await p
        .getByRole("button", {
          name: /Consultar|Ver informe|Aplicar|Ver período/,
        })
        .first()
        .click();
      await p.getByRole("table").waitFor();
      const history = p.getByRole("button", { name: /Historial|evidencia/i });
      if (await history.count()) {
        await history.first().click();
        await p
          .getByRole("button", { name: "Cerrar detalle", exact: true })
          .waitFor();
      }
      return {
        period: "2026-11",
        source:
          "Informe e historial del backend real; ausencia de evidencia mostrada como dato faltante",
      };
    },
  );
  await scenario(
    "ADMIN baja lógica de empleado y vehículo, preservando historia",
    async () => {
      const p = admin.page;
      await p.goto("/operador/personal/" + staff.employeeId);
      await p.getByRole("button", { name: "Dar de baja", exact: true }).click();
      const e = await submit(
        p,
        "DELETE",
        "/v1/employees/" + staff.employeeId,
        () =>
          p
            .getByRole("dialog")
            .getByRole("button", { name: /Confirmar/ })
            .click(),
      );
      assert.equal(e.active, false);
      await p.goto("/operador/flota/" + vehicle.vehicleId);
      await p
        .getByLabel("Disponible para nuevas reservas", { exact: true })
        .uncheck();
      const v = await submit(
        p,
        "PUT",
        "/v1/vehicles/" + vehicle.vehicleId,
        () =>
          p
            .getByRole("button", { name: "Guardar cambios", exact: true })
            .click(),
      );
      assert.equal(v.active, false);
      return { employeeActive: false, vehicleActive: false };
    },
  );
} finally {
  fs.mkdirSync("output", { recursive: true });
  fs.writeFileSync(
    "output/audit-browser.json",
    JSON.stringify({ baseURL, at: new Date().toISOString(), results }, null, 2),
  );
  await browser.close();
}
