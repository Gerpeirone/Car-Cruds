// Real fault checks, strictly limited to an isolated cc-startup-audit-* project.
// REGRESSION_ADMIN_TOKEN must belong to that project's private .env.
import assert from "node:assert/strict";
import { randomUUID } from "node:crypto";
import { execFileSync, spawnSync } from "node:child_process";
import fs from "node:fs";
import { chromium } from "playwright-core";

const project = process.env.REGRESSION_PROJECT;
assert.match(project || "", /^cc-startup-audit-[a-z0-9-]+$/);
assert.ok(process.env.REGRESSION_ADMIN_TOKEN);
const docker = (...args) => execFileSync("docker", args, { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }).trim();
const web = project + "-web-1";
assert.equal(docker("inspect", "--format", '{{index .Config.Labels "com.docker.compose.project"}}', web), project);
const port = docker("port", web, "8080/tcp").split(":").at(-1);
const baseURL = "http://localhost:" + port;
const browser = await chromium.launch({ executablePath: process.env.BROWSER, headless: true });
const results = [];
const suffix = randomUUID().slice(0, 8);
const day = (n) => {
  const today = new Intl.DateTimeFormat("en-CA", {timeZone:"America/Buenos_Aires",year:"numeric",month:"2-digit",day:"2-digit"}).format(new Date());
  const d = new Date(today + "T12:00:00Z"); d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
};
async function scenario(name, fn) {
  try {
    const detail = await fn(); results.push({name,status:"PASS",detail}); console.log("PASS " + name);
  } catch (error) {
    results.push({name,status:"FAIL",error:error.message.split("\n")[0]}); throw error;
  }
}
async function response(page, method, path, action) {
  const [r] = await Promise.all([
    page.waitForResponse(r => r.request().method() === method && new URL(r.url()).pathname === path),
    action(),
  ]);
  return r;
}
async function signup() {
  const ctx = await browser.newContext({baseURL});
  const page = await ctx.newPage(); page.setDefaultTimeout(20000);
  const email = "regresion-" + randomUUID() + "@example.test", password = "Prueba #9 " + randomUUID();
  await page.goto("/registro");
  for (const [label,value] of Object.entries({Nombre:"Prueba",Apellido:"Regresión",DNI:String(Math.floor(20000000+Math.random()*60000000)),Teléfono:"3515550123","Correo electrónico":email,Contraseña:password,"Confirmar contraseña":password}))
    await page.getByLabel(label,{exact:true}).fill(value);
  const r = await response(page,"POST","/v1/auth/register",()=>page.getByRole("button",{name:"Crear cuenta",exact:true}).click());
  assert.equal(r.status(),201);
  const account = await r.json(); await page.waitForURL("**/panel");
  return {ctx,page,email,password,id:account.id};
}
async function waitFor(fn, label) {
  const deadline = Date.now()+45000;
  while (Date.now()<deadline) {
    if (await fn()) return;
    await new Promise(resolve=>setTimeout(resolve,500));
  }
  throw new Error("Timeout: " + label);
}
let admin, customer, vehicle, reservation;
const traceID = randomUUID().replaceAll("-","");
const correlationPrefix = "regression-" + suffix + "-";
try {
  admin = await signup();
  const promoted = await admin.ctx.request.put("/v1/admin/accounts/"+admin.id,{
    headers:{Authorization:"Bearer "+process.env.REGRESSION_ADMIN_TOKEN},
    data:{role:"admin",expectedRole:"client"},
  });
  assert.equal(promoted.status(),200);
  await admin.page.getByRole("button",{name:"Cerrar sesión",exact:true}).click();
  await admin.page.getByRole("heading",{name:"Encontrá tu próximo auto",exact:true}).waitFor();
  await admin.page.goto("/iniciar-sesion");
  await admin.page.getByLabel("Correo electrónico",{exact:true}).fill(admin.email);
  await admin.page.getByLabel("Contraseña",{exact:true}).fill(admin.password);
  await admin.page.getByRole("button",{name:"Iniciar sesión",exact:true}).click();
  await admin.page.waitForURL("**/operador");
  customer = await signup();

  await scenario("PostgreSQL caído conserva cookies y permite recuperar sesión",async()=>{
    const p=customer.page;
    await p.goto("/perfil");
    await p.getByText(customer.email,{exact:true}).waitFor();
    const before=(await customer.ctx.cookies()).filter(c=>c.name.includes("carcruds"));
    docker("stop",project+"-postgres-1");
    try {
      await p.reload();
      await p.getByRole("heading",{name:"No pudimos verificar tu sesión",exact:true}).waitFor();
      assert.equal(await p.getByRole("link",{name:"Iniciar sesión",exact:true}).count(),0);
      const after=(await customer.ctx.cookies()).filter(c=>c.name.includes("carcruds"));
      assert.deepEqual(after,before);
      await p.screenshot({path:"output/regression-session-unavailable.png"});
    } finally { docker("start",project+"-postgres-1"); }
    await waitFor(async()=> {
      try { docker("exec",project+"-postgres-1","pg_isready","-U","postgres");return true; }catch{return false;}
    },"PostgreSQL ready");
    await p.getByRole("button",{name:"Volver a intentar",exact:true}).click();
    await p.getByText(customer.email,{exact:true}).waitFor();
    return {cookiesPreserved:true,recoveredWithoutLogin:true};
  });

  await scenario("Alta con Indexer caído informa éxito y demora de búsqueda; año validado",async()=>{
    const p=admin.page;
    docker("stop",project+"-indexer-1");
    try {
      await p.goto("/operador/flota/nuevo");
      const values={Marca:"Regresion",Modelo:"Prueba"+suffix,Patente:"RG"+String(Math.floor(Math.random()*1000)).padStart(3,"0")+"UI",Año:"2024",Categoría:"sedan","Tarifa diaria en pesos (ARS)":"10000"};
      for(const[label,value]of Object.entries(values))await p.getByLabel(label,{exact:true}).fill(value);
      const year=p.getByLabel("Año",{exact:true});
      const max=Number(await year.getAttribute("max"));
      await year.fill(String(max+1));
      assert.equal(await year.evaluate(el=>el.checkValidity()),false);
      await year.fill("1900");
      assert.equal(await year.evaluate(el=>el.checkValidity()),true);
      await year.fill(String(max));
      const r=await response(p,"POST","/v1/vehicles",()=>p.getByRole("button",{name:"Registrar vehículo",exact:true}).click());
      assert.equal(r.status(),201); vehicle=await r.json();
      const submitted=r.request().postDataJSON();
      await p.getByText(/Vehículo registrado.*puede demorar/).waitFor();
      assert.equal((await admin.ctx.request.get("/v1/vehicles/"+vehicle.vehicleId)).status(),200);
      const search=await (await admin.ctx.request.get("/v1/vehicles/search?q="+encodeURIComponent("Prueba"+suffix))).json();
      assert.ok(!search.items.some(v=>v.vehicleId===vehicle.vehicleId));
      for(const bad of [-1,1899,max+1,2024.5]) {
        const invalid=await admin.ctx.request.post("/v1/vehicles",{data:{...submitted,vehicleId:"invalid-"+randomUUID(),year:bad}});
        assert.equal(invalid.status(),400);
        if(Number.isInteger(bad))assert.equal((await invalid.json()).code,"INVALID_VEHICLE_YEAR");
      }
      await p.screenshot({path:"output/regression-indexer-pending.png"});
      return {vehicleId:vehicle.vehicleId,status:201,sourceReadable:true,searchPending:true,maxYearAccepted:max,invalidYearsRejected:4};
    } finally {docker("start",project+"-indexer-1");}
  });
  await scenario("Indexer recuperado publica el vehículo pendiente",async()=>{
    await waitFor(async()=>{
      const r=await admin.ctx.request.get("/v1/vehicles/search?q="+encodeURIComponent("Prueba"+suffix));
      if(!r.ok())return false;
      return (await r.json()).items.some(v=>v.vehicleId===vehicle.vehicleId);
    },"search catches up");
    return {vehicleId:vehicle.vehicleId,indexed:true};
  });

  await customer.page.route("**/v1/me/reservations**",async route=>{
    await route.continue({headers:{...await route.request().allHeaders(),"X-Request-ID":correlationPrefix+randomUUID(),"traceparent":"00-"+traceID+"-0123456789abcdef-01"}});
  });
  await scenario("Reserva personal conserva rutas, correlación y contexto de traza",async()=>{
    const p=customer.page;
    await p.goto("/catalogo/"+vehicle.vehicleId);
    await p.getByLabel("Fecha de retiro").fill(day(2));
    await p.getByLabel("Fecha de devolución").fill(day(4));
    await p.getByRole("button",{name:/Consultar disponibilidad/}).click();
    await p.getByRole("button",{name:/Revisar mi reserva/}).click();
    const created=await response(p,"POST","/v1/me/reservations",()=>p.getByRole("button",{name:/Confirmar reserva/}).click());
    assert.equal(created.status(),201);reservation=await created.json();
    await p.waitForURL("**/cuenta/reservas/"+reservation.id);
    await p.getByRole("heading",{name:reservation.id,exact:true}).waitFor();
    await p.goto("/cuenta/mis-alquileres");
    await p.locator('a[href="/cuenta/reservas/'+reservation.id+'"]').waitFor();
    const proc=spawnSync("docker",["logs",project+"-rentals-1","--since","10m"],{encoding:"utf8"});
    assert.equal(proc.status,0);
    const logs=(proc.stdout+"\n"+proc.stderr).split("\n").flatMap(line=>{try{return [JSON.parse(line)];}catch{return [];}});
    const requests=logs.filter(v=>v.msg==="http_request"&&v.request_id?.startsWith(correlationPrefix));
    for(const [method,route,status]of [
      ["POST","POST /v1/me/reservations",201],
      ["GET","GET /v1/me/reservations/{id}",200],
      ["GET","GET /v1/me/reservations",200],
    ]) {
      const hit=requests.find(v=>v.method===method&&v.route===route&&v.status===status);
      assert.ok(hit,"Missing route "+route);assert.equal(hit.trace_id,traceID);
    }
    return {reservationId:reservation.id,traceID,routes:requests.map(v=>({method:v.method,route:v.route,status:v.status,requestID:v.request_id,traceID:v.trace_id}))};
  });
  await scenario("Retiro anticipado muestra restricción de fechas y conserva RESERVED",async()=>{
    const p=admin.page;
    await p.goto("/operador/reservas?id="+reservation.id);
    await p.getByRole("button",{name:"Registrar retiro",exact:true}).click();
    const r=await response(p,"POST","/v1/reservations/"+reservation.id+"/pickup",()=>p.getByRole("dialog").getByRole("button",{name:"Confirmar operación",exact:true}).click());
    assert.equal(r.status(),409);assert.equal((await r.json()).code,"PICKUP_OUTSIDE_PERIOD");
    await p.getByText(/El retiro debe registrarse desde la fecha de inicio/).waitFor();
    assert.equal((await (await admin.ctx.request.get("/v1/reservations/"+reservation.id)).json()).status,"RESERVED");
    await p.screenshot({path:"output/regression-pickup-date.png"});
    return {http:409,code:"PICKUP_OUTSIDE_PERIOD",state:"RESERVED"};
  });
} finally {
  for(const service of ["postgres","indexer"]) {try{docker("start",project+"-"+service+"-1");}catch{}}
  if(reservation&&customer)await customer.ctx.request.delete("/v1/me/reservations/"+reservation.id).catch(()=>{});
  if(vehicle&&admin) {
    const current=await (await admin.ctx.request.get("/v1/vehicles/"+vehicle.vehicleId)).json().catch(()=>null);
    if(current){const {updatedAt,...body}=current; await admin.ctx.request.put("/v1/vehicles/"+vehicle.vehicleId,{data:{...body,active:false,version:current.version}}).catch(()=>{});}
  }
  fs.mkdirSync("output",{recursive:true});
  fs.writeFileSync("output/manual-regressions.json",JSON.stringify({project,baseURL,at:new Date().toISOString(),results},null,2));
  await browser.close();
}
