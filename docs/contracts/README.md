# Contratos propios e integración

> **Revisión — 07/12/2026:** versiones vigentes en el repositorio: Empleados/Gimnasio **0.5.0**, API administrativa clínica **0.4.0**, Clientes **0.4.0** y Alquileres **0.3.0**. La capacidad para Gimnasio se publica desde el 11/11/2026 en `https://57-156-56-201.sslip.io/v1/employees` y su contrato en `https://57-156-56-201.sslip.io/contracts/employees-openapi.json` ([DESPLIEGUE](../DESPLIEGUE.md#verificación-en-azure-del-11112026)). La VM ejecuta `309a443`: ese despliegue publica Empleados 0.5.0, igual que la rama actual, pero conserva Clientes 0.2.0 y Alquileres 0.2.0 hasta su actualización ([DESPLIEGUE §6.J](../DESPLIEGUE.md#j-actualizar-la-vm-a-la-revisión-final-de-la-rama-featureauth-security-improvements-preparado-no-ejecutado)). Las filas siguientes que mencionan 0.4.0 o 0.3.0 para Empleados y Clínica describen revisiones anteriores.

## Referencia completa y visor Swagger

La [guía de endpoints](../API.md) documenta las **53 operaciones HTTP auditadas** al 6 de diciembre de 2026, incluidos Clientes, Flota y disponibilidad/métricas. Cada contrato explica parámetros, cuerpos, permisos, respuestas y ejemplos ficticios. Ejecutar `go run ./cmd/apidocs` desde la raíz y abrir [Swagger UI](http://127.0.0.1:8090/api/); no requiere servicios activos ni credenciales y permite seleccionar las seis API propias vigentes. El visor de lectura incluye recursos locales; los contratos históricos y los del proveedor se conservan separados.

| Contrato agregado | Cobertura |
| --- | --- |
| [customers-openapi.json](customers-openapi.json) | 11 operaciones de clientes, autenticación y administración de cuentas; contrato 0.4.0 sin campos de licencia |
| [fleet-openapi.json](fleet-openapi.json) | 7 operaciones de catálogo, búsqueda, ficha, tarifa, escritura versionada y reindexación |
| [operations-openapi.json](operations-openapi.json) | 2 operaciones técnicas comunes: disponibilidad de instancia y métricas |

Los contratos de Alquileres, Empleados e integración clínica se completaron con ejemplos y explicaciones; mantienen sus versiones funcionales y no anuncian cambios de comportamiento. La verificación `scripts/check-api-docs.py` valida OpenAPI, referencias, ejemplos y correspondencia con las rutas implementadas; sus dependencias y reproducción se describen en la guía. No acredita pruebas con proveedores ni acuerdos externos.

## Estado y antecedentes de las integraciones

El equipo de Gimnasio puede usar la [guía de integración](INTEGRACION_GIMNASIO.md) para configurar el acceso, validar el contrato servido y ejecutar la prueba conjunta.

**Revisión vigente — 23/10/2026:** personal/gimnasio usa la versión 0.5.0: la 0.4.0 agrega `/status` sobre la 0.3.0 y la 0.5.0 suma el historial de evidencia solo para el operador, y la API administrativa clínica usa la 0.3.0. Empleados administra exclusivamente personal registrado ([ADR-018](../adr/ADR-018-empleados-sin-candidatos.md)); [ADR-019](../adr/ADR-019-consumo-turnos-socios.md) adapta el flujo clínico a Turnos para socios 1.0.0 fijado a `c0b65f4`. Nuevos vínculos, intenciones y envíos que puedan crear exigen empleado activo; seguimiento previo de inactivos se conserva. La lista y membresías del gimnasio no cambian. Pruebas locales y aceptación externa se registran por separado.

Actualización del 22 de octubre: [API administrativa de hospital](clinic-integration-openapi.json), versión 0.1.0, y [contrato observado de Turnos de Octi](providers/octi-turnos-observed.openapi.json). El segundo documenta código publicado, no un acuerdo bilateral ni el OpenAPI oficial del proveedor. Guía de configuración, uso y recuperación: [COMUNICACION-HOSPITAL](../COMUNICACION-HOSPITAL.md). Se conserva la lista e intercambio propio del gimnasio.

| Campo | Valor |
| --- | --- |
| Versión documental | 0.5 |
| Fecha | 7 de diciembre de 2026 (versiones vigentes y URL pública) |
| Estado | API propias implementadas; acuerdos externos pendientes |

Empleados concentra la integración con el gimnasio del grupo de Pablo y el hospital del grupo de Octi, denominado Clínica en el diseño. La implementación de una API propia no constituye aceptación del consumidor. Los contratos y accesos de esos proveedores siguen pendientes en [INTEGRACIONES](../INTEGRACIONES.md).

| Artefacto | Capacidad | Estado |
| --- | --- | --- |
| [employees-openapi.json](employees-openapi.json) | Lista de empleados activos, estado laboral por ID, administración de empleados y evidencia/informe de membresías | Contrato OpenAPI 3.0.3 de la API propia implementada, versión 0.4.0 provisional; agrega la lectura puntual de estado y conserva lista y evidencia de 0.3.0 |
| [employees-openapi-draft.json](employees-openapi-draft.json) y [EMPLOYEES.md](EMPLOYEES.md) | Propuesta inicial de lista compartida | Antecedente de diseño; no es un acuerdo externo ni la referencia completa del servicio actual |
| [rentals-openapi.json](rentals-openapi.json) | Disponibilidad, reservas, mantenimiento, retiro y devolución | Contrato del backend propio implementado; revisar junto con [su guía](../../services/rentals/README.md) |
| [openapi-v1.json](openapi-v1.json) y [RESERVAS.md](RESERVAS.md) | Disponibilidad/reservas de entrega 1 | Contrato histórico 1.0.0 del mock; conservado sin cambiar su significado |
| [clinic-integration-openapi.json](clinic-integration-openapi.json) | Vinculación, intenciones, seguimiento e informe de turnos de empleados | API administrativa propia 0.3.0, con `nextAttemptAt` opcional; no expone clave ni procedencia interna |
| [Turnos para socios](providers/octi-turnos-partner-v1.openapi.json) | Contrato oficial del hospital, versión 1.0.0 | Copia exacta de `c0b65f4`; consume POST/GET de turnos por gateway con credencial e idempotencia |
| [CLINIC.md](CLINIC.md) y [contrato observado](providers/octi-turnos-observed.openapi.json) | Antecedente y revisión antigua de Turnos | Referencia histórica fijada a `5e4c210`; sus evidencias no acreditan el contrato nuevo |

## API propia de Empleados

`GET /v1/employees` está disponible por gateway local para `gym`, `admin` y `service`. Devuelve empleados activos, exclusivamente `employeeId` y `displayName`. La paginación utiliza `page` desde 1, `pageSize` predeterminado 20 y máximo 100; conteo e ítems de una página provienen de la misma instantánea de PostgreSQL. No existe una instantánea compartida entre páginas, ni debe inferirse una baja laboral por una ausencia transitoria en el recorrido.

Las operaciones administrativas requieren `admin`; el gimnasio no puede modificar empleados ni consultar informes internos. La API clínica mantiene `personKind`/`personId` con único tipo `employee`. Los ejemplos son ficticios. Los tokens locales se generan fuera de Git; no se publican credenciales ni URL de producción.

[ADR-017](../adr/ADR-017-contrato-empleados.md) sustituye D8 histórico y registra esta capacidad propia. Población, bajas, identidad externa, compatibilidad, acceso y condiciones de consumo deben acordarse antes de presentar la integración como validada.

## Validación y publicación

La verificación reproducible propia es `go run ./cmd/checkshared -url http://127.0.0.1:8080 -env .env`. En una máquina consumidora con `AUTH_GYM_TOKEN` se utiliza `-url https://<host>` sin el archivo de credenciales del servidor. Comprueba `401` sin token/con token inválido, lista mínima y paginación, entrada inválida y `403` para lecturas administrativas/integraciones; realiza únicamente GET y no imprime nombres ni credenciales. No sustituye al test de contrato que deberá acordarse con el consumidor.

Las pruebas locales verifican la API propia. La prueba conjunta con el gimnasio, su servidor consumidor y el intercambio económico continúan pendientes; [ACUERDO-GIMNASIO](../ACUERDO-GIMNASIO.md) contiene el perfil semántico propuesto y los acuerdos operativos pendientes. El escenario de contrato clínico se adapta al gateway original de `c0b65f4`, con autenticación e idempotencia; sus resultados se registran al ejecutarlo. Los resultados previos de `5e4c210` no acreditan esta adaptación. La prueba conjunta y la operación pública siguen pendientes.

La capacidad compartida deberá permanecer accesible hasta finalizar la evaluación una vez publicada. La URL pública y la fecha de publicación figuran en la revisión del 7 de diciembre, al comienzo de este documento; la forma de publicación (HTTPS mediante Caddy delante del gateway) está en [DESPLIEGUE](../DESPLIEGUE.md). La API de reservas del mock conserva su historial y no se utiliza como integración actual del gimnasio.
