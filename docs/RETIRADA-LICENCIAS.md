# Cambio de alcance: retirada de licencias de conducir

Fecha: 6 de diciembre de 2026. Rama: feature/auth-security-improvements.

El responsable del proyecto confirmó expresamente retirar la funcionalidad, después de ser informado de RN-02 y RF-03 y del registro de aprobación del alcance anterior. La decisión se documenta en [ADR-023](adr/ADR-023-retirada-licencias.md). El nuevo flujo es registro e inicio de sesión → reserva de vehículo disponible → retiro por empleado o administrador → devolución → alquiler finalizado.

## Correspondencia frontend/backend

| Operación | Backend y contrato | Frontend | Regla vigente y evidencia |
| --- | --- | --- | --- |
| Registro y login | Clientes: POST /v1/auth/register, POST /v1/auth/login | /registro, /iniciar-sesion | Crea perfil activo en la misma transacción. Escenario 1 de navegador |
| Alta de cliente operativo | Clientes: POST /v1/customers | /operador/clientes/nuevo | Solo id, name y active. Sin fecha ni campos adicionales. Escenario 4 |
| Listado y consulta de clientes | Clientes: GET /v1/customers, GET /v1/customers/{id} | /operador/clientes, editor de perfil | Columnas Cliente, Estado y Acciones. DTO con id, name, active y version |
| Actualización de perfil | Clientes: PUT /v1/customers/{id} | /operador/clientes/:id; enlace Gestionar perfil desde cuentas | Nombre y estado, versión optimista y conflicto ante edición obsoleta. Escenario 4 e integración PostgreSQL |
| Reserva personal | Alquileres: POST /v1/me/reservations | Catálogo, ficha y confirmación personal | Los tres roles pueden reservar para sí mismos. Cliente existente y activo. Escenario 3 y script roles |
| Reserva operativa | Alquileres: POST /v1/reservations | /operador/reservas/nueva | ADMIN/EMPLOYEE. Cliente inactivo rechazado con 422 CUSTOMER_NOT_ELIGIBLE. Escenarios 4 y 5 |
| Retiro | Alquileres: POST /v1/reservations/{id}/pickup | Ficha de reserva y confirmación de retiro | ADMIN/EMPLOYEE. Revalida estado activo del cliente, vigencia de reserva y ocupación física. Escenarios 3 y 5 |
| Devolución | Alquileres: POST /v1/reservations/{id}/return | Ficha de reserva y confirmación de devolución | ADMIN/EMPLOYEE. Requiere ACTIVE, conserva repetición y evento de finalización. El estado inactivo posterior del cliente no impide devolver |
| Cuenta personal e historial propio | Alquileres: GET /v1/me/reservations y GET /v1/me/reservations/{id} | Mis alquileres y detalle | Aislamiento por propietario para los tres roles. La cuenta recién registrada ve COMPLETED tras recargar |

No había rutas exclusivas de licencias. Se retiran los atributos de modelos, DTO, solicitudes y respuestas de Clientes, así como la regla Eligible y la excepción registeredAccount en Alquileres. El adaptador HTTP entre servicios conserva validación de id y active, timeout y límites de respuesta. Los consumidores y herramientas del repositorio se actualizan conjuntamente.

Clientes OpenAPI pasa a 0.4.0 y Alquileres a 0.3.0. Se mantienen las 53 operaciones existentes. Los consumidores antiguos deben omitir los campos retirados porque se rechazan campos desconocidos.

## Base de datos

La migración 006_retire_driving_license.sql conserva la columna nullable license_valid_until y añade su condición de dato histórico. Las migraciones anteriores permanecen intactas. No se eliminan filas, tablas, bases ni volúmenes.

Las escrituras activas omiten esa columna. Los perfiles nuevos quedan con NULL y los anteriores conservan sus valores, aun después de editar nombre o estado. Una prueba de integración repite la migración y comprueba un perfil con fecha histórica vencida, la conservación del valor y un alta nueva sin fecha.

En cc-own-rentals se comprobaron **18 valores históricos no nulos**, con la misma huella antes y después de la migración y las pruebas: 7f4ecc3541738fc12a9817c1ac989855. El método y resultado se guardan en [la evidencia JSON](evidence/retirada-licencias-2026-12-06.json).

## Pruebas ejecutadas

- go test ./... aprobado con GODEBUG=goindex=0 como ajuste local del índice Go. TEST_CUSTOMERS_DATABASE_URL y TEST_RENTALS_DATABASE_URL apuntaron al PostgreSQL existente; las pruebas usaron esquemas aislados. Incluye concurrencia de agenda, idempotencia, persistencia, versión optimista, inbox y contratos.
- Frontend: build TypeScript/Vite aprobado. Suite con 78 tests aprobados y 2 pruebas opt-in ejecutadas por separado con servicios reales: ambas aprobadas. Total: 80 casos. En la primera ejecución el test de registro excedió 5 segundos; la repetición con --testTimeout=15000 aprobó la suite, sin modificar su implementación.
- scripts/check-api-docs.py: 53 operaciones y 288 ejemplos válidos.
- scripts/ui-review/audit.mjs: 12 escenarios aprobados con Chrome y backend Docker real. Incluyen registro, perfil, alquiler personal nuevo completo, clientes, reserva operativa, retiro, devolución, recuperación idempotente, mantenimiento y regresiones de navegación.
- scripts/ui-review/roles.mjs: ADMIN, EMPLOYEE y CUSTOMER aprobados. Cada rol reservó y canceló su propio alquiler desde la web. Se verificaron restricciones de flota, personal, cuentas y aislamiento de alquileres mediante llamadas directas a API.
- Comprobación visual automatizada adicional: encabezados exactos Cliente, Estado y Acciones y formulario de alta sin entradas de fecha. Captura local en output/customers-without-driving-license.png.
- Docker Compose construyó customers, rentals y web y recreó únicamente esos contenedores dentro de cc-own-rentals. Los tres quedaron saludables. Se conservaron la instancia, los puertos y los datos.

La implementación y los contratos de Hospital y Gimnasio no se modificaron. Los escenarios de regresión verificaron informes del gimnasio y vínculo/intención local del Hospital. Esto no acredita envío a un proveedor hospitalario real: continúa el pendiente externo de la auditoría previa por configuración del proveedor ausente. Esta retirada de alcance no declara finalizada aquella auditoría integral.

Las únicas referencias restantes a la funcionalidad retirada corresponden a migraciones y conservación histórica, pruebas de ausencia/preservación y documentos históricos expresamente reemplazados. Las licencias de bibliotecas y tipografías son ajenas al dominio y se conservan.

## Reproducción local

Abrir [Car-Cruds](http://localhost:64592). Usar las cuentas locales de los tres roles. En el panel, Clientes permite alta y edición de nombre/estado. Desde el catálogo una cuenta nueva puede reservar; el empleado abre la reserva en el panel y confirma retiro y devolución.

Las pruebas de navegador reciben contraseñas mediante TEST_ADMIN_PASSWORD, TEST_EMPLOYEE_PASSWORD y TEST_CUSTOMER_PASSWORD y BROWSER apunta al ejecutable local de Chrome. No se guardan credenciales en el repositorio.

Evidencia reproducible: [retirada-licencias-2026-12-06.json](evidence/retirada-licencias-2026-12-06.json). No se realizó merge a main.
