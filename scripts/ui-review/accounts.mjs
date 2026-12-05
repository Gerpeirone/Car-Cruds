// Browser integration with the real Caddy, gateway and a disposable local database.
// Path: create account -> log in -> catalog -> vehicle detail -> back to the
// catalog -> profile -> reload -> new tab -> log out, plus credential and
// permission checks. Only a loopback HTTPS origin and a fictitious user.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { randomUUID } from "node:crypto";
import { chromium, request } from "playwright-core";

const base = new URL(process.env.ACCOUNT_TEST_URL || "https://localhost");
if (
  base.protocol !== "https:" ||
  !["localhost", "127.0.0.1"].includes(base.hostname) ||
  base.username ||
  base.password ||
  base.search ||
  base.hash ||
  base.pathname !== "/"
) {
  throw new Error(
    "ACCOUNT_TEST_URL debe ser un origen HTTPS de laboratorio en loopback.",
  );
}
if (!process.env.BROWSER)
  throw new Error("Definir BROWSER con la ruta al navegador.");
const browser = await chromium.launch({
  executablePath: process.env.BROWSER,
  headless: true,
});
const context = await browser.newContext({
  baseURL: base.origin,
  ignoreHTTPSErrors: true,
});
const email = `cuenta-${randomUUID()}@example.test`;
const dni = String(10000000 + Math.floor(Math.random() * 89999999));
const password = `  Frase ficticia #${randomUUID()}  `;
const cookieName = "__Host-carcruds-access";
const steps = [];
const step = (name) => steps.push(name);
// Every API response the page receives: no 401 may appear while the session lives.
const unauthorized = [];
context.on("response", (response) => {
  const url = new URL(response.url());
  if (
    url.pathname.startsWith("/v1/") &&
    url.pathname !== "/v1/auth/me" &&
    url.pathname !== "/v1/auth/login" &&
    url.pathname !== "/v1/auth/refresh" &&
    response.status() === 401
  )
    unauthorized.push(`${response.request().method()} ${url.pathname}`);
});
const loginForm = (page) =>
  page.getByRole("heading", { name: "Bienvenido de nuevo" });
async function expectSignedIn(page) {
  const nav = page.getByRole("navigation", { name: "Cuenta" });
  await nav.getByRole("button", { name: "Cerrar sesión" }).waitFor();
  assert.equal(
    await loginForm(page).count(),
    0,
    `se pidió iniciar sesión en ${page.url()}`,
  );
}

try {
  const page = await context.newPage();
  await page.goto(base.href);
  await page
    .getByRole("navigation", { name: "Cuenta" })
    .getByRole("link", { name: "Crear cuenta" })
    .click();
  await page.screenshot({
    path: "output/auth-registration.png",
    fullPage: true,
  });
  await page.getByLabel("Nombre", { exact: true }).fill("Ana");
  await page.getByLabel("Apellido", { exact: true }).fill("Laboratorio");
  await page.getByLabel("DNI", { exact: true }).fill(dni);
  await page.getByLabel("Teléfono").fill("3511234567");
  await page.getByLabel("Correo electrónico").fill(email);
  await page.getByLabel("Contraseña", { exact: true }).fill(password);
  await page.getByLabel("Confirmar contraseña").fill(password);
  await page.getByRole("button", { name: "Crear cuenta" }).click();
  await page.waitForURL("**/panel");
  await page.getByRole("heading", { name: "Hola, Ana" }).waitFor();
  await page
    .getByRole("navigation", { name: "Cuenta" })
    .getByRole("button", { name: "Cerrar sesión" })
    .click();
  await page.goto(new URL("/iniciar-sesion", base).href);
  await loginForm(page).waitFor();
  await page.setViewportSize({ width: 390, height: 844 });
  await page.screenshot({
    path: "output/auth-login-mobile.png",
    fullPage: true,
  });
  assert.equal(
    await page.evaluate(
      () => document.documentElement.scrollWidth > innerWidth,
    ),
    false,
  );
  await page.setViewportSize({ width: 1280, height: 900 });
  step("registro y sesión automática");
  // A second registration with another password must not replace the first.
  const api = await request.newContext({
    baseURL: base.origin,
    ignoreHTTPSErrors: true,
  });
  const other = "Otra frase ficticia #1 distinta";
  const repeated = await api.post("/v1/auth/register", {
    data: {
      firstName: "Otra",
      lastName: "Persona",
      dni,
      phone: "3511234567",
      email: email.toUpperCase(),
      password: other,
      passwordConfirmation: other,
    },
  });
  assert.equal(repeated.status(), 409);
  assert.equal(
    (
      await api.post("/v1/auth/login", { data: { email, password: other } })
    ).status(),
    401,
  );
  assert.equal(
    (
      await api.post("/v1/auth/login", {
        data: { email, password: password.trim() },
      })
    ).status(),
    401,
    "la contraseña se recortó",
  );
  await api.dispose();
  step("duplicado sin cambios y contraseña exacta");

  await page.getByLabel("Correo electrónico").fill(email);
  await page
    .getByLabel("Contraseña", { exact: true })
    .fill("contraseña incorrecta de prueba");
  await page.getByRole("button", { name: "Iniciar sesión" }).click();
  await page.getByText("El correo o la contraseña no son correctos.").waitFor();
  step("contraseña incorrecta");

  await page
    .getByLabel("Correo electrónico")
    .fill(`  ${email.toUpperCase()}  `);
  await page.getByLabel("Contraseña", { exact: true }).fill(password);
  await page.getByRole("button", { name: "Iniciar sesión" }).click();
  await page.waitForURL("**/panel");
  await page
    .getByRole("navigation", { name: "Cuenta" })
    .getByRole("link", { name: "Catálogo", exact: true })
    .click();
  await expectSignedIn(page);
  const accountID=(await (await page.request.get("/v1/auth/me")).json()).id;
  const cookie = (await context.cookies()).find(
    (value) => value.name === cookieName,
  );
  assert.ok(
    cookie?.httpOnly &&
      cookie.secure &&
      cookie.sameSite === "Strict" &&
      cookie.path === "/" &&
      !cookie.domain.startsWith("."),
  );
  assert.ok(
    cookie.expires * 1000 > Date.now() + 10 * 60 * 1000,
    "la cookie no conserva la vigencia de la sesión",
  );
  assert.equal(
    await page.evaluate(() => document.cookie.includes("carcruds-access")),
    false,
    "cookie legible desde JavaScript",
  );
  assert.equal(
    await page
      .evaluate(
        () =>
          JSON.stringify({ ...localStorage }) +
          JSON.stringify({ ...sessionStorage }),
      )
      .then((s) => s.includes(cookie.value)),
    false,
  );
  step("login con correo normalizado y cookie segura");

  // Several catalog/detail round trips exercise both Flota replicas behind NGINX.
  for (let i = 0; i < 2; i++) {
    const fallback=page.getByRole("button",{name:/sin b.squeda/});
    if(await fallback.count())await fallback.click();
    await page.getByRole("link", { name: /^Ver / }).first().click();
    await page.waitForURL("**/catalogo/*");
    await page
      .getByText(
        "Para reservar, solicitá la habilitación de tu licencia al equipo.",
      )
      .waitFor();
    await expectSignedIn(page);
    await page.getByRole("link", { name: "Volver a la flota" }).click();
    await page.waitForURL("**/catalogo");
    if(await page.getByRole("button",{name:/sin b.squeda/}).count())await page.getByRole("button",{name:/sin b.squeda/}).click();
    await page.getByRole("link", { name: /^Ver / }).first().waitFor();
    await expectSignedIn(page);
  }
  step("catálogo → ficha → catálogo (x2)");

  await page.getByRole("link", { name: "Mi perfil" }).click();
  await page.getByText(email, { exact: true }).waitFor();
  await page.reload();
  await page.getByText(email, { exact: true }).waitFor();
  await page
    .getByRole("navigation", { name: "Cuenta" })
    .getByRole("link", { name: "Catálogo", exact: true })
    .click();
  await page.getByRole("link", { name: /^Ver / }).first().click();
  await page.waitForURL("**/catalogo/*");
  const detailUrl = page.url();
  await page.reload();
  await page
    .getByText(
      "Para reservar, solicitá la habilitación de tu licencia al equipo.",
    )
    .waitFor();
  await expectSignedIn(page);
  await page.goto(base.href);
  await page.getByRole("link", { name: "Explorar el catálogo" }).waitFor();
  step("perfil, recarga de perfil y de ficha, portada");

  const tab = await context.newPage();
  await tab.goto(detailUrl);
  await tab
    .getByText(
      "Para reservar, solicitá la habilitación de tu licencia al equipo.",
    )
    .waitFor();
  await expectSignedIn(tab);
  await tab.close();
  step("nueva pestaña");

  assert.deepEqual(unauthorized, [], "respuestas 401 durante la sesión");
  const denied = await page.request.post("/v1/vehicles", { data: {} });
  assert.equal(denied.status(), 403);
  await page.goto(new URL("/flota/alta", base).href);
  await page.getByRole("heading", { name: "Acceso denegado" }).waitFor();
  const refresh = (await context.cookies()).find(
    (c) => c.name === "__Secure-carcruds-refresh",
  );
  assert.ok(
    refresh?.httpOnly && refresh.secure && refresh.path === "/v1/auth/",
  );
  assert.equal(
    (await page.request.post("/v1/auth/refresh", { data: {} })).status(),
    200,
  );
  step("autorización y renovación");
  await page
    .getByRole("navigation", { name: "Cuenta" })
    .getByRole("button", { name: "Cerrar sesión" })
    .click();
  await page.waitForURL(base.href);
  await page
    .getByRole("heading", { name: "Encontrá tu próximo auto" })
    .waitFor();
  assert.equal((await page.request.get("/v1/auth/me")).status(), 401);
  await page.goto(new URL("/catalogo", base).href);
  await loginForm(page).waitFor();
  const replay = await request.newContext({
    baseURL: base.origin,
    ignoreHTTPSErrors: true,
  });
  try {
    const headers = { Cookie: refresh.name + "=" + refresh.value };
    assert.equal(
      (await replay.post("/v1/auth/refresh", { headers, data: {} })).status(),
      401,
    );
  } finally {
    await replay.dispose();
  }
  step("cierre de sesión y cookie revocada");
  if (process.env.ACCOUNT_TEST_POSTGRES_CONTAINER) {
    assert.match(accountID,/^[a-f0-9-]{36}$/);
    execFileSync("docker",["exec",process.env.ACCOUNT_TEST_POSTGRES_CONTAINER,"psql","-U","postgres","-d","customers","-c","UPDATE customer_accounts SET role='employee' WHERE id='"+accountID+"'"],{stdio:"pipe"});
    await page.goto(new URL("/iniciar-sesion",base).href);
    await page.getByLabel("Correo electrónico").fill(email);
    await page.getByLabel("Contraseña",{exact:true}).fill(password);
    await page.getByRole("button",{name:"Iniciar sesión"}).click();
    await page.waitForURL("**/panel");
    await page.getByRole("navigation",{name:"Cuenta"}).getByRole("link",{name:"Registrar vehículo",exact:true}).click();
    const model="Prueba "+randomUUID().slice(0,8);
    await page.getByLabel("Marca",{exact:true}).fill("Prueba");
    await page.getByLabel("Modelo",{exact:true}).fill(model);
    const plate="UI"+String(Math.floor(Math.random()*1000)).padStart(3,"0")+"AR";
    await page.getByLabel("Patente",{exact:true}).fill(plate);
    await page.getByLabel("Año",{exact:true}).fill("2024");
    await page.getByLabel("Categoría",{exact:true}).fill("sedan");
    await page.getByLabel("Tarifa diaria en pesos (ARS)",{exact:true}).fill("10000");
    await page.getByRole("button",{name:/Registrar vehículo/}).click();
    await page.getByText("Vehículo registrado.",{exact:true}).waitFor();
    const duplicate=await page.request.post("/v1/vehicles",{data:{vehicleId:"test-"+randomUUID(),plate,year:2024,brand:"Prueba",model,category:"sedan",transmission:"manual",seats:5,dailyRateMinor:1000000,currency:"ARS"}});
    assert.equal(duplicate.status(),409);
    let indexed=false;
    for(let i=0;i<20;i++){
      const data=await (await page.request.get("/v1/vehicles/search?q="+encodeURIComponent(model))).json();
      indexed=!!data.items?.some(v=>v.model===model);
      if(indexed)break;
      await new Promise(resolve=>setTimeout(resolve,500));
    }
    assert.ok(indexed,"el alta debe llegar a Solr mediante RabbitMQ");
    await page.getByRole("navigation",{name:"Cuenta"}).getByRole("button",{name:"Cerrar sesión"}).click();
    step("alta de empleado, patente duplicada e indexación real");
  }
  console.log(`PASS: ${steps.join(" · ")}`);
} finally {
  await browser.close();
}
