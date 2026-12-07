# ADR-022 Autenticación de cuentas

> **Auditoría final — 07/12/2026:** se verificaron por gateway 72 casos de autenticación y autorización: JWT vencido, alterado, sin firma (`alg=none`), con otra clave, emisor, audiencia o rol inválido; encabezados de identidad falsificados; ownership; origen cruzado y rotación de refresh. La vigencia del access JWT tras logout o cambio de rol se confirmó como límite documentado; ver [auditoría final](../AUDITORIA-FINAL.md).

Estado propuesto para revisión de la rama feature/auth-security-improvements.

## Decisión

Clientes conserva PostgreSQL y Argon2id. Firma JWT Ed25519 de corta duración para verificación distribuida mediante clave pública. El navegador recibe cookies HttpOnly, Secure y SameSite Strict. El refresh aleatorio se almacena como digest SHA-256 y rota mediante UPDATE atómico con vencimiento absoluto.

El registro asigna client y rechaza campos desconocidos. La autorización pertenece al servicio dueño del recurso. El gateway refuerza permisos de alta de vehículos. La identidad proviene del token verificado. CrossOriginProtection y JSON protegen escrituras con cookies. Logs HTTP y contadores registran resultados sin credenciales.

## Consecuencias

El access token conserva una ventana de validez tras el cierre de sesión. La clave privada pertenece exclusivamente a Clientes. Se conservan credenciales técnicas para integraciones. Los vehículos históricos sin patente y cuentas sin DNI permanecen utilizables. Las altas nuevas validan identidad y patente única. Alquilar requiere habilitación de conductor.

Consultar [Seguridad y autenticación](../SEGURIDAD-AUTENTICACION.md) para operación, demostración y límites.
