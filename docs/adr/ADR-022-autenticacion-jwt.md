# ADR-022 Autenticación de cuentas

> **Auditoría final — 07/12/2026:** se verificaron por gateway 72 casos de autenticación y autorización: JWT vencido, alterado, sin firma (`alg=none`), con otra clave, emisor, audiencia o rol inválido; encabezados de identidad falsificados; ownership; origen cruzado y rotación de refresh. La vigencia del access JWT tras logout o cambio de rol se confirmó como límite documentado; ver [auditoría final](../AUDITORIA-FINAL.md).

Estado: implementado en `main` (PR #19) y verificado por la auditoría final. Complementa D1, D5 y D10.

## Contexto

Hasta noviembre, el gateway y los servicios autenticaban con credenciales Bearer por aplicación (`admin`, `client`, `gym`, `service`): no identificaban a la persona, no permitían el ownership de reservas por cuenta ni registrar quién operaba. El panel del operador y «Mis alquileres» necesitaban identidad individual y roles, verificables por cada servicio sin consultar a Clientes en cada solicitud.

## Decisión

Clientes conserva PostgreSQL y Argon2id. Firma JWT Ed25519 de corta duración para verificación distribuida mediante clave pública. El navegador recibe cookies HttpOnly, Secure y SameSite Strict. El refresh aleatorio se almacena como digest SHA-256 y rota mediante UPDATE atómico con vencimiento absoluto.

El registro asigna client y rechaza campos desconocidos. La autorización pertenece al servicio dueño del recurso. El gateway refuerza permisos de alta de vehículos. La identidad proviene del token verificado. CrossOriginProtection y JSON protegen escrituras con cookies. Logs HTTP y contadores registran resultados sin credenciales.

## Alternativas consideradas

| Alternativa | Motivo para no adoptarla |
| --- | --- |
| Conservar sólo tokens por aplicación | Sin identidad individual: no hay ownership por cuenta ni roles por persona |
| JWT con secreto compartido (HS256) | Cada servicio verificador tendría también la capacidad de firmar; Ed25519 deja la clave privada sólo en Clientes |
| Sesión opaca consultada en Clientes por cada solicitud | Agrega una llamada síncrona y una dependencia de Clientes a todas las operaciones |
| Access token de larga duración sin refresh | Amplía la ventana de uso de un token robado; se prefiere access breve con refresh rotativo |

## Consecuencias

El access token conserva una ventana de validez tras el cierre de sesión. La clave privada pertenece exclusivamente a Clientes. Se conservan credenciales técnicas para integraciones. Los vehículos históricos sin patente y cuentas sin DNI permanecen utilizables. Las altas nuevas validan identidad y patente única. Alquilar requiere un cliente activo ([ADR-023](ADR-023-retirada-licencias.md)).

Consultar [Seguridad y autenticación](../SEGURIDAD-AUTENTICACION.md) para operación, demostración y límites.
