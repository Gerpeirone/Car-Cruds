# ADR-024 — Consumo ampliado de Turnos para socios

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D9: consumo del proveedor |
| Decisiones complementadas | D5: comunicación; D10: resiliencia; D11: observabilidad |
| Fecha | 9 de diciembre de 2026 (registro de una decisión implementada el 10 y 11 de noviembre de 2026) |
| Estado | Implementado en `main` (`65226bf`, `19da991`, `b3abf8c`) y desplegado en Azure con `309a443`; ensayo conjunto de caída y aceptación formal del hospital pendientes |
| Sustituye parcialmente | [ADR-019](ADR-019-consumo-turnos-socios.md): alcance de operaciones consumidas, alternativa diferida, tabla de rechazos y versión del contrato administrativo |
| Conserva | ADR-019: idempotencia, reclamo durable, enfriamiento, timeout, ausencia de reintentos automáticos y elegibilidad de empleados activos; [ADR-018](ADR-018-empleados-sin-candidatos.md): alcance exclusivo de empleados |

## 1. Contexto

ADR-019 decidió consumir **exclusivamente** `POST /v1/appointments` y `GET /v1/appointments/{id}` del contrato Turnos para socios 1.0.0 y difirió el catálogo de médicos, la cancelación saliente, los consumos/facturación, el frontend y el despliegue. Esa delimitación correspondía al alcance de la entrega 2.

El 10 de noviembre de 2026 el grupo de Octi publicó la API en `https://api-turnos.srv1779429.hstgr.cloud/v1`. Para la presentación grupal, el operador necesitaba elegir un médico existente en lugar de escribir un identificador, y verificar que un reenvío idempotente no generara un segundo cargo. Ambas necesidades requieren operaciones que ADR-019 había excluido. El 11 de noviembre, una solicitud fuera de la agenda semanal del médico quedó como resultado desconocido (`CLINIC_UNAVAILABLE`) porque el adaptador no reconocía el rechazo `422 OUTSIDE_SCHEDULE`, agregado en `main` del proveedor (`73e9e28`) sin cambiar la versión 1.0.0 ([caso `e89403e0`](../COMUNICACION-HOSPITAL.md)).

Como la decisión anterior declaraba excluidas o diferidas esas operaciones, su incorporación se registra como una decisión nueva y no como una nota de avance.

## 2. Decisión

### Operaciones consumidas

| Operación del proveedor | Operación propia de Empleados | Permiso | Uso |
| --- | --- | --- | --- |
| `POST /v1/appointments` | `POST /v1/employees/clinic/requests/{requestId}/submit` | Según ADR-019 | Sin cambios |
| `GET /v1/appointments/{id}` | `POST /v1/employees/clinic/requests/{requestId}/refresh` | Según ADR-019 | Sin cambios |
| `GET /v1/doctors` | `GET /v1/employees/clinic/doctors` | `admin` | Catálogo para elegir médico en el panel; ingreso manual si el hospital no responde |
| `GET /v1/usage?period=AAAA-MM` | `GET /v1/employees/clinic/usage?period=AAAA-MM` | `admin`, `service` | Facturación mensual informada por el hospital: precio vigente, totales y cargos |

Las dos lecturas nuevas utilizan un puerto separado, `ClinicDirectory` (`services/employees/application/clinic.go`), implementado por el mismo adaptador. Son de solo lectura: cualquier falla se informa como indisponibilidad y nunca modifica una solicitud guardada. Comparten el límite de ocho llamadas simultáneas al hospital y las protecciones del adaptador (timeout configurable, redirecciones deshabilitadas, sin registrar la clave). La llamada sigue saliendo directamente de Empleados; el navegador nunca llama al hospital.

Car Cruds muestra la facturación tal como la informa el proveedor. No calcula ni codifica una tarifa, no la convierte en precio aceptado y no incorpora facturación propia.

### Rechazo fuera de agenda

`422 OUTSIDE_SCHEDULE` se incorpora a los rechazos de negocio definitivos, junto con `LEAD_TIME_TOO_SHORT`: la solicitud queda `rejected`, sin turno, cargo ni `nextAttemptAt`, y no vuelve a enviarse. El hospital rechaza ese caso dentro de su transacción y antes de insertar el turno, por lo que no existe un efecto externo que conciliar. Se exige coincidencia exacta de estado y código: otra combinación, como `409 OUTSIDE_SCHEDULE`, conserva la clasificación `unknown / CLINIC_UNAVAILABLE` de ADR-019.

### Registro por llamada

Cada llamada al hospital produce un log JSON `clinic.call` con operación, identificador ya validado, estado HTTP, código del proveedor (solo si tiene forma de código), resultado y causa (`timeout`, `transport`, `unexpected_status`, `invalid_body`, entre otras). No se registran clave, encabezados, cuerpos, mensajes libres ni datos del paciente.

### Contrato propio

El contrato administrativo clínico ([clinic-integration-openapi.json](../contracts/clinic-integration-openapi.json)) pasa de 0.3.0 a **0.4.0** al agregar las dos lecturas. Es un cambio aditivo: las operaciones de 0.3.0 conservan su forma. La copia del contrato del proveedor ([octi-turnos-partner-v1.openapi.json](../contracts/providers/octi-turnos-partner-v1.openapi.json)) deja de ser idéntica a `c0b65f4` en un solo punto: el 10/11 se agregó la URL pública del proveedor en `servers` (`65226bf`). Operaciones y esquemas no cambiaron.

### Qué se conserva de ADR-019

Clave idempotente igual a `requestId` y guardada antes de la red; reclamo bajo bloqueo con espera durable de diez segundos; como máximo un intento por acción explícita; enfriamiento mínimo de diez segundos, ampliado por `Retry-After` en 429; timeout de 100 ms a 5 s (inicial 2 s); clasificaciones `CLINIC_UNAUTHORIZED`, `CLINIC_RATE_LIMITED`, `CLINIC_IDEMPOTENCY_CONFLICT`, `CLINIC_UNAVAILABLE` y `CLINIC_NOT_FOUND`; empleado activo para vínculos, intenciones y envíos que puedan crear; intenciones antiguas sin procedencia nunca reenviadas como POST. La **cancelación saliente** sigue excluida: Car Cruds registra cancelaciones informadas por el hospital, pero no cancela turnos.

## 3. Alternativas consideradas

| Alternativa | Evaluación |
| --- | --- |
| Mantener el alcance de ADR-019 | El operador debía conocer identificadores de médicos y no podía comprobar desde Car Cruds que un reenvío no generara un segundo cargo |
| Consumir catálogo y facturación desde el frontend | Incumple el enunciado 4.1: la llamada al proveedor debe salir del microservicio responsable; además expondría la clave |
| Copiar el catálogo o la facturación en PostgreSQL | Introduce una copia que puede quedar desactualizada y una responsabilidad de sincronización sin necesidad demostrada |
| Tratar `OUTSIDE_SCHEDULE` como resultado desconocido | Invita a reintentar un rechazo que el proveedor garantiza sin efecto; desconocido se reserva para fallas que no permiten saber si hubo turno |
| Incorporar también la cancelación saliente | Agrega un comando con efecto económico y externo sin un flujo de negocio propio que lo requiera |

## 4. Consecuencias

- Empleados depende del hospital también para mostrar catálogo y facturación. Si el hospital no responde, esas lecturas devuelven indisponibilidad y el panel permite ingresar el médico manualmente; las solicitudes guardadas no cambian.
- Las lecturas compiten con los envíos por el mismo cupo de ocho llamadas. Un pico de consultas de catálogo puede rechazar momentáneamente un envío, que conserva su intención durable.
- La facturación mostrada es la del proveedor; una diferencia con lo esperado se resuelve con el hospital, no en Car Cruds.
- La prueba de contrato fijada al proveedor no cubre `OUTSIDE_SCHEDULE` (sección 5).

## 5. Validación y evidencia

| Verificación | Resultado registrado |
| --- | --- |
| Pruebas del adaptador y de HTTP | `directory_test.go` (adaptador y HTTP) para catálogo y facturación; `client_test.go`, `log_test.go` y `clinic_outcome_test.go` (PostgreSQL real) para `OUTSIDE_SCHEDULE`: rechazo sin segundo POST; 503 y timeout siguen inciertos con espera y sin reintento automático; los logs no contienen la clave |
| Prueba de contrato | `integration/cliniccontract` se ejecuta en CI contra el código original del proveedor fijado en `c0b65f4` (`.github/workflows/ci.yml`) y llama `GET /v1/employees/clinic/doctors` y `GET /v1/employees/clinic/usage`, además de comparar la facturación del proveedor antes y después del envío |
| Proveedor real, 10/11/2026 | Catálogo con dos médicos; facturación sin cargos; turno reservado y confirmado; reenvío con el mismo resultado; facturación final con exactamente una reserva ([evidencia](../evidence/hospital-live-2026-11-10.json)) |

**Límite de la prueba de contrato.** `OUTSIDE_SCHEDULE` fue agregado por el proveedor en `73e9e28`, posterior al commit fijado. Su tratamiento está cubierto por pruebas del adaptador con el código documentado, no por la prueba de contrato. Actualizar el commit fijado requiere verificar que el resto del contrato no cambió.

## 6. Pendientes

Ensayo conjunto de caída o lentitud del hospital (enunciado 4.1, punto 5) y aceptación formal del proveedor. La tarifa publicada por el hospital no se trata como condición económica acordada.

## 7. Referencias e historial

[COMUNICACION-HOSPITAL](../COMUNICACION-HOSPITAL.md), [contrato del proveedor](../contracts/providers/octi-turnos-partner-v1.openapi.json), [API](../API.md). Material en `clases.zip`: `teoria/07-resiliencia.md` y `teoria/08-estilos-arquitectura-backend.md`.

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.1 | 9 de diciembre de 2026 | Registra la ampliación implementada el 10 y 11 de noviembre: catálogo, facturación, `OUTSIDE_SCHEDULE`, registro por llamada y contrato administrativo 0.4.0 |
