# Cumplimiento del enunciado oficial — matriz de trazabilidad

| Campo | Valor |
| --- | --- |
| Fecha | 7 de diciembre de 2026; referencias a ADR actualizadas el 9 de diciembre de 2026 (D9 en [ADR-024](adr/ADR-024-consumo-turnos-ampliado.md) y versiones de los ADR revisados), sin cambiar los estados |
| Fuente | Enunciado oficial del Práctico Integrador 2026 (PDF de 10 páginas, secciones 1 a 7). [Enunciado TP Final.md](../Enunciado%20TP%20Final.md) es una versión compacta equivalente |
| Revisión auditada | Rama `feature/auth-security-improvements`, desde `f737cec`, más los cambios de esta revisión. `main` = `8f43bf5`; Azure = `309a443` |
| Método | Lectura del código y de la documentación, verificación de evidencias fechadas y pruebas nuevas sólo donde faltaba evidencia vigente. Un requisito no se aprueba por la mera existencia de una tecnología o un archivo |
| Guía de defensa | [GUIA-DEFENSA.md](GUIA-DEFENSA.md) |

**Estados.** **CUMPLE**: implementado y verificado con evidencia vigente. **PARCIAL**: implementado con una brecha interna. **NO CUMPLE**: falta. **PENDIENTE EXTERNO**: depende de otro grupo, de la cátedra o de una acción de publicación o despliegue todavía no autorizada. **NO APLICA**: no corresponde al proyecto.

El enunciado tiene tres huecos: no tiene sección 2.4, remite el formato de los ADR a una sección 8 inexistente y no fija un porcentaje de cobertura. Esta matriz no los completa con supuestos.

## Resumen

| Estado | Requisitos |
| --- | --- |
| CUMPLE | 1.1, 1.2; 2.1, 2.2, 2.3, 2.5a, 2.5b, 2.6, 2.7, 2.8, 2.9, 2.10, 2.11a, 2.11b, 2.11c, 2.12a, 2.12b, 2.12c, 2.12d; 3.1 a 3.7; 4.1a, 4.1c, 4.1d, 4.2a, 4.2b, 4.2c, 4.2d, 4.2e; D1 a D13; 6.1, 6.2, 6.3; PG-1 a PG-12; DI-1 a DI-9 |
| PARCIAL | 1.3 (cambio de alcance de licencias sin aprobación docente registrada) |
| PENDIENTE EXTERNO | 2.12e (versión final en `main`); 4.1b (operatividad continua de la capacidad publicada, con la VM desactualizada); 4.1e (aceptación del Gimnasio); 4.2f (demostración de la caída del proveedor en la jornada conjunta) |
| NO CUMPLE | Ninguno |
| NO APLICA | 7 (bonus no anunciado en la Entrega 2) |

Para entregar faltan: aprobar e integrar la rama en `main` con la CI en verde, actualizar Azure con el procedimiento preparado, confirmar con la cátedra la retirada de licencias y cerrar con Gimnasio y Hospital la aceptación y el ensayo de falla conjunto. El detalle está en la sección [Acciones para la entrega](#acciones-para-la-entrega).

## 1. Dominio

| # | Requisito | Implementación | Archivos | Evidencias y pruebas | Estado | Acción |
| --- | --- | --- | --- | --- | --- | --- |
| 1.1 | Dominio distinto del de Desarrollo de Software, distinto entre grupos y aprobado | Alquiler de vehículos de una concesionaria, con gestión de personal integrada con Gimnasio y Hospital | [SPEC](../SPEC.md), [ENTREGA-1](ENTREGA-1.md) | La aprobación docente figura como control resuelto de la Entrega 1, confirmado por el grupo el 11/10/2026 (commit `3f09f44`). No hay un acta de la cátedra en el repositorio | CUMPLE | Ninguna |
| 1.2 | La acción principal no es sólo un ABM: tiene restricciones, estados, validaciones y consecuencias | Reserva: exclusión de períodos superpuestos (RN-03), una sola ganadora concurrente (RN-04), idempotencia (RN-05), precio congelado (RN-06) y ciclo `RESERVED → ACTIVE → COMPLETED` o `CANCELLED` (RN-07 a RN-10). La devolución emite `RentalCompleted.v1` hacia el historial | [repository.go](../services/rentals/adapters/postgres/repository.go), [domain](../services/rentals/domain), [SPEC §5–6](../SPEC.md#5-reglas-de-negocio-y-criterios-de-aceptación) | 0 reservas duplicadas y 0 respuestas 503 en 480 reservas concurrentes en vivo; idempotencia 12×201 con un único id ([funcional en vivo](evidence/auditoria-final-2026-12-07/redespliegue-vivo-funcional.json)) | CUMPLE | Ninguna |
| 1.3 | Coherencia entre el alcance aprobado, SPEC e implementación | SPEC, BACKLOG, REQUERIMIENTOS y código coinciden en RN-01 a RN-14. La versión aprobada en octubre exigía en RN-02 una licencia vigente; el 06/12 el responsable del proyecto la retiró ([ADR-023](adr/ADR-023-retirada-licencias.md)). RN-15 a RN-22 dependen de los acuerdos con Gimnasio y Hospital | [SPEC](../SPEC.md), [RETIRADA-LICENCIAS](RETIRADA-LICENCIAS.md), migración `006_retire_driving_license.sql` | Retirada verificada: 18 valores históricos conservados con la misma huella ([evidencia](evidence/retirada-licencias-2026-12-06.json)). **No hay aprobación docente registrada del cambio**, y la retirada no está en `main` | PARCIAL | Confirmar con la cátedra la retirada de licencias antes de integrarla. Si no se acepta, revertir el alcance (la columna histórica permite restaurarlo) |

## 2. Requisitos de arquitectura y desarrollo

| # | Requisito | Implementación | Archivos | Evidencias y pruebas | Estado | Acción |
| --- | --- | --- | --- | --- | --- | --- |
| 2.1 | Al menos tres microservicios y un API gateway; dos patrones de arquitectura interna diferentes | Cuatro servicios (Clientes, Flota, Alquileres, Empleados) y gateway Go. **Capas**: Clientes en `services/customers/{presentation,business,data}` (`business` no importa HTTP ni SQL); Flota en un paquete separado por archivos (`http.go` → `service.go` → `mongo.go`/`solr.go`/`cache.go`). **Hexagonal**: Alquileres y Empleados (`domain` sin infraestructura, `application` sólo depende de `domain`, adaptadores en `adapters/`) | [cmd/gateway](../cmd/gateway/main.go), [services](../services), [ADR-002](adr/ADR-002-arquitectura-interna.md) | Dependencias entre paquetes verificadas con sus `import` en esta revisión. Los 17 servicios de `cc-own-rentals` están saludables. Las carpetas `services/*/src/` son marcadores `.gitkeep` de la entrega 1, sin código | CUMPLE | En la defensa, mostrar Clientes como ejemplo de Capas: su frontera por paquetes es más clara que la de Flota |
| 2.2 | Interfaz web que centraliza la interacción y soporta todas las funcionalidades | React con catálogo, búsqueda, reserva, Mis alquileres, panel del operador (flota, clientes, reservas, retiro, devolución, mantenimiento, cuentas) y Personal, Gimnasio y Hospital | [frontend/src](../frontend/src), [AUDITORIA-FRONTEND-BACKEND](AUDITORIA-FRONTEND-BACKEND.md) | 53 operaciones HTTP comparadas con 26 recorridos: 23 verificados en navegador y 3 del Hospital implementados y verificados con el proveedor real el 10/11 ([evidencia](evidence/hospital-live-2026-11-10.json)). Las operaciones técnicas sin pantalla (métricas, reindexación, recepción máquina a máquina) están justificadas. Vitest: 88 PASS y 2 omitidas (recorridos live) | CUMPLE | Ninguna |
| 2.3 | Balanceo sobre un servicio con dos o más instancias, detección de instancias caídas y distribución observable | NGINX `fleet-lb` en round-robin hacia `fleet-a` y `fleet-b`: `max_fails=3 fail_timeout=30s` (detección pasiva), `proxy_next_upstream error timeout` con 2 intentos y resolución DNS cada 10 s | [nginx.conf](../load-balancer/nginx.conf), [ADR-012](adr/ADR-012-balanceo-carga.md), [tablero](../infra/grafana/dashboards/car-cruds.json) | Retirada y recuperación de una réplica ([resilience.json](evidence/resilience.json), [POSTMORTEM](POSTMORTEM.md)); `X-Service-Instance` en el smoke. **Corregido en esta revisión:** paneles de solicitudes por réplica y de réplicas disponibles. En vivo, `fleet-a` y `fleet-b` recibieron 0,359 sol./s cada una | CUMPLE | Límite aceptado: la detección pasiva produjo 3 respuestas 503 al retirar una réplica (D12) |
| 2.5a | Síncrona: timeout, errores, respuestas tardías o ausentes y política de reintentos | Alquileres → Clientes/Flota: 1 s por llamada dentro de un presupuesto de 5 s, errores clasificados (`DEPENDENCY_UNAVAILABLE`, 409 de negocio). Respuesta perdida: repetición con la misma `Idempotency-Key`. Las escrituras no se reintentan solas; NGINX reintenta una vez ante error de conexión o timeout. Empleados → Hospital: `CLINIC_TIMEOUT` 2 s, resultado desconocido conservado, un intento por acción y recuperación explícita | [ADR-016](adr/ADR-016-comunicacion-v2.md), [ADR-019](adr/ADR-019-consumo-turnos-socios.md), [dependencies](../services/rentals/adapters/dependencies), [clinic](../services/employees/adapters/clinic) | Pruebas del adaptador (timeouts, 5xx, cuerpos inválidos, 429 con `Retry-After`); idempotencia por HTTP en vivo; recuperación de respuesta perdida en la auditoría | CUMPLE | Ninguna |
| 2.5b | Asíncrona: publicar y consumir un evento de dominio y tratar los mensajes fallidos | `RentalCompleted.v1` (outbox de Alquileres → RabbitMQ → inbox e historial de Clientes) y `VehicleChanged.v1` (outbox de Flota → indexador). Fallidos: reintentos diferidos de 5 s a 5 min, cola de fallidos con motivo, alertas y reproceso con `cmd/historyreplay` | [consumer.go](../services/customers/data/consumer.go), [history_replay.go](../services/customers/data/history_replay.go), [ADR-016](adr/ADR-016-comunicacion-v2.md) | 39 comprobaciones de caídas, inválidos, agotamiento, reproceso y alertas ([auditoría §15.2](AUDITORIA-FINAL.md#152-pruebas-en-el-entorno-aislado)); integración real con RabbitMQ; `messagecheck` en vivo | CUMPLE | Ninguna |
| 2.6 | Búsqueda con motor, paginación, filtros, ordenamiento, índice sincronizado y retraso máximo definido | Solr: `page` (≥ 1) y `pageSize` (1–100); filtros marca, categoría, transmisión, plazas y texto; orden `price_asc`/`price_desc` con desempate por id; sincronización por outbox y versión condicional; reindexación administrativa. Retraso máximo: 5 s (D6) | [solr.go](../services/fleet/solr.go), [http.go](../services/fleet/http.go), [ADR-006](adr/ADR-006-busqueda.md) | **Agregado en esta revisión:** la prueba contra Solr real verifica orden descendente, páginas consecutivas y página vacía al final (PASS). En vivo: orden ascendente y descendente, páginas sin solapamiento, filtros y rechazos 400 de `pageSize=101` y de un orden desconocido, 8/8 PASS ([evidencia](evidence/cumplimiento-2026-12-07/vivo-busqueda-paginacion-orden.json)). Frescura bajo carga: máximo 1,32 s | CUMPLE | Límite aceptado: la reconstrucción con índice sombra no está implementada; se reconstruye en el mismo core |
| 2.7 | Caché en un flujo de lectura relevante, justificada por una necesidad observable y con métricas de impacto | Cache-aside versionado de la ficha de vehículo en Redis (TTL 60 s), circuit breaker y métricas `fleet_cache_requests_total` y `fleet_source_reads_total` | [cache.go](../services/fleet/cache.go), [ADR-007](adr/ADR-007-cache.md) | Comparación equivalente: en caliente 0 lecturas de fichas a MongoDB, deshabilitada ≈ 1494/s; rendimiento +7,6 % ([evidencia](evidence/auditoria-final-2026-12-07/aislado-cache-fria-caliente-deshabilitada.json)). Paneles 8 y 9 de Grafana | CUMPLE | Ninguna |
| 2.8 | Almacenamiento por servicio, uno relacional y otro no relacional; una operación sin duplicación ni pérdida | PostgreSQL (Clientes, Alquileres y Empleados, una base y credenciales por servicio) y MongoDB (Flota). Reserva: exclusión GiST, idempotencia durable, serialización por vehículo; devolución y evento en la misma transacción (outbox) | [ADR-015](adr/ADR-015-persistencia-v2.md), [ADR-004](adr/ADR-004-consistencia-concurrencia.md) | `TestRealPostgresManyConcurrentReservationsResolveAsConflicts`, `TestRealPostgresAgendaLockIsPerVehicle`; 1 reserva y 1 agenda por carrera en SQL; un historial por devolución | CUMPLE | Ninguna |
| 2.9 | Dependencias por servicio, comportamiento ante falla o lentitud, al menos un mecanismo de protección, caída provocada en POSTMORTEM | Tabla de dependencias en D10; deadlines, bulkheads (gateway 64, lectura de Flota 32), circuit breaker de caché, fallback a MongoDB, outbox y reintentos diferidos | [ADR-010](adr/ADR-010-resiliencia.md), [POSTMORTEM](POSTMORTEM.md) | Caídas de una réplica, Redis, RabbitMQ y Solr (14/10); caídas de la base de Clientes de 10 s y 75 s (07/12); Redis detenido bajo carga | CUMPLE | Ninguna |
| 2.10 | Logs estructurados, métricas y tablero | Logs JSON con `request_id`, `trace_id`, `span_id` e instancia; métricas Prometheus en los siete procesos; tablero Grafana; además trazas en Jaeger y nueve alertas | [http.go](../internal/platform/http.go), [prometheus](../infra/prometheus), [car-cruds.json](../infra/grafana/dashboards/car-cruds.json), [ADR-011](adr/ADR-011-observabilidad.md) | Traza de reserva con 7 spans ([evidencia](evidence/trace-reservation-2026-11-08.json)); simulacro de alertas ([evidencia](evidence/alert-drill-2026-11-09.json)); alertas del historial activadas y resueltas | CUMPLE | Límite: Prometheus y Grafana no están habilitados en Azure |
| 2.11a | Tests unitarios sobre reglas de negocio relevantes, con cobertura de calidad | Unitarios de dominio y aplicación en los cuatro servicios | `*_test.go` en `services/*` | Cobertura con dependencias reales ([evidencia](evidence/cumplimiento-2026-12-07/cobertura-backend.json)). Total de servicios e `internal/`: **66,4 %** (2408/3626 sentencias). Alquileres: dominio 95,8 %, aplicación 68,8 %. Empleados: dominio 96,8 %, aplicación 80,7 %. Clientes: negocio 66,7 %. Flota 48,7 % | CUMPLE | El enunciado no fija un umbral. Puntos bajos: `rentals/adapters/messaging` 12,8 % (el publicador se prueba por smoke) y Flota. Frontend: 75,6 % de sentencias, 75,0 % de ramas, 73,8 % de funciones y 77,3 % de líneas ([evidencia](evidence/cumplimiento-2026-12-07/cobertura-frontend.json)); se agregaron pruebas de la reserva operativa y del cambio de rol |
| 2.11b | Tests de integración por servicio contra una dependencia real | Clientes: PostgreSQL y RabbitMQ. Flota: MongoDB, Redis y Solr. Alquileres: PostgreSQL. Empleados: PostgreSQL. Contrato del Hospital contra su código fijado | `*_integration_test.go`, [cliniccontract](../integration/cliniccontract/contract_test.go) | `go test -race ./...` con dependencias reales: 262 PASS, 0 FAIL, 1 SKIP (el contrato del Hospital, que la CI ejecuta) | CUMPLE | Ninguna |
| 2.11c | Tests de carga documentados y analizados | `cmd/load` con carga cerrada; `cmd/auditcheck -scenarios load` | [ADR-013](adr/ADR-013-capacidad-costos.md), [auditoría §5](AUDITORIA-FINAL.md#5-métricas-reales) | De 1 a 128 trabajadores; límites 64 y 256 comparados; ficha con y sin Redis; límite principal identificado | CUMPLE | Ninguna |
| 2.12a | Un único repositorio público | `Gerpeirone/Car-Cruds` | — | La API pública de GitHub informa `visibility: public` (consulta del 07/12/2026) | CUMPLE | Ninguna |
| 2.12b | Estrategia de ramas, revisiones e integración | Ramas de trabajo y pull request con aprobación del equipo antes de integrar en `main` | [AGENTS.md](../AGENTS.md), [ci.yml](../.github/workflows/ci.yml) | 14 pull requests integrados en `main` (#5 a #19); CI de backend y frontend aprobada sobre `309a443` | CUMPLE | Ninguna |
| 2.12c | Puesta en marcha local única, automatizada y documentada, sin configuración manual | `go run ./cmd/localup`: genera `.env` con credenciales aleatorias, construye e inicia todas las dependencias y espera su disponibilidad | [localup](../cmd/localup), [README](../README.md#ejecución-local) | La auditoría final levantó un entorno limpio con `localup` desde `git archive` | CUMPLE | Ninguna |
| 2.12d | Secretos fuera del repositorio | `.env` y `.env.*` ignorados; credenciales generadas localmente | [.gitignore](../.gitignore), [.env.example](../.env.example) | Escaneo de los 427 archivos versionados contra 30 valores sensibles de dos `.env` y patrones de JWT, claves privadas y URL con contraseña: 0 secretos (sólo un ejemplo ficticio en una prueba). Ningún `.env` real en el historial | CUMPLE | Ninguna |
| 2.12e | Versión final evaluable en la rama principal | `main` = `8f43bf5` (PR #19). La rama tiene 17 commits sin integrar, incluidos los de esta revisión | — | `git rev-list --count origin/main..HEAD` = 17 (07/12/2026, cierre de la verificación) | PENDIENTE EXTERNO | Abrir el pull request, obtener la aprobación del equipo, verificar la CI e integrar. Diferido deliberadamente |

## 3. Documentación

| # | Requisito | Implementación | Archivos | Evidencias | Estado | Acción |
| --- | --- | --- | --- | --- | --- | --- |
| 3.1 | README: dominio, objetivo, flujo principal, ejecución local, acceso a la parte desplegada y mapa de documentación | Presentación, URL pública, `localup`, Swagger y tabla de documentos | [README](../README.md) | **Actualizado en esta revisión:** estado de la rama frente a `main` y Azure, enlaces a esta matriz y a la guía de defensa | CUMPLE | Ninguna |
| 3.2 | SPEC o artefacto equivalente: funcionalidades, reglas y criterios de aceptación | SPEC (RN-01 a RN-22), BACKLOG (épicas e historias con Dado/Cuando/Entonces), REQUERIMIENTOS (RF/RNF con trazabilidad) | [SPEC](../SPEC.md), [BACKLOG](BACKLOG.md), [REQUERIMIENTOS](REQUERIMIENTOS.md) | Coherentes con la implementación de alquiler; RN-15 a RN-22 marcadas como dependientes de acuerdos externos | CUMPLE | Ver 1.3 |
| 3.3 | ARCHITECTURE: servicios, responsabilidades, datos, comunicaciones y distribución, con texto y diagramas | C4 de contexto y contenedores, eventos, persistencia, propiedad de datos, secuencia de una solicitud y topología de Azure | [ARCHITECTURE](ARCHITECTURE.md), [DESPLIEGUE §1](DESPLIEGUE.md#1-topología) | **Actualizado en esta revisión:** estado al 07/12, nueve alertas, reproceso del historial y filas de limitaciones | CUMPLE | Ninguna |
| 3.4 | ADR: decisiones obligatorias y relevantes, un archivo por decisión, reemplazos marcados | ADR-001 a ADR-023; los reemplazados se conservan con su sucesor indicado | [índice](adr/README.md) | Ver la sección 5. **Corregido en esta revisión:** índice al día; contexto y alternativas en ADR-022 | CUMPLE | Ninguna |
| 3.5 | `docs/contracts/README.md`: contrato, versiones, ejemplos, errores e información para el consumidor | Índice de contratos OpenAPI 3.0.3 versionados, guía del Gimnasio y contrato fijado del Hospital | [contracts/README](contracts/README.md), [INTEGRACION_GIMNASIO](contracts/INTEGRACION_GIMNASIO.md) | `check-api-docs.py`: 53 operaciones y 288 ejemplos válidos. **Corregido en esta revisión:** el README indicaba Empleados 0.4.0 y Clínica 0.3.0 (vigentes: 0.5.0 y 0.4.0) y la URL pública como pendiente | CUMPLE | Ninguna |
| 3.6 | POSTMORTEM: impacto, línea temporal, detección, respuesta, causa y acciones | Ensayo del 14/10 completo, con notas de los ensayos posteriores | [POSTMORTEM](POSTMORTEM.md) | **Actualizado en esta revisión:** estado de cada acción de mejora (breaker, alertas y reproceso implementados) | CUMPLE | Ninguna |
| 3.7 | Limitaciones conocidas y deuda técnica en ARCHITECTURE | Sección 9 con tipo y mitigación por fila | [ARCHITECTURE §9](ARCHITECTURE.md#9-limitaciones-conocidas-y-deuda-técnica-aceptada) | Filas revisadas el 07/12 | CUMPLE | Ninguna |

## 4. Integración entre grupos

### 4.1 Capacidad publicada para el Gimnasio

| # | Requisito | Implementación | Archivos | Evidencias | Estado | Acción |
| --- | --- | --- | --- | --- | --- | --- |
| 4.1a | Contrato formal y versionado en `docs/contracts/`: operaciones, entradas y salidas, errores, autenticación, idempotencia, versión vigente y ejemplos | OpenAPI 3.0.3 Empleados **0.5.0**: lista de activos (`employeeId`, `displayName`), estado laboral, recepción de evidencia de membresías (idempotencia por `sourceReference` y versión) e informe. Bearer `gym` con vencimiento opcional | [employees-openapi.json](contracts/employees-openapi.json), [INTEGRACION_GIMNASIO](contracts/INTEGRACION_GIMNASIO.md), [ADR-017](adr/ADR-017-contrato-empleados.md) | `check-api-docs.py` PASS; `checkshared` en vivo PASS (401, 403, lista mínima, paginación) | CUMPLE | Ninguna |
| 4.1b | Primera versión operativa en un entorno accesible y operativa hasta el final de la evaluación | Azure: `https://57-156-56-201.sslip.io/v1/employees` y contrato en `/contracts/employees-openapi.json` | [DESPLIEGUE](DESPLIEGUE.md#verificación-en-azure-del-11112026) | Verificado el 11/11/2026 sobre `309a443`. No se volvió a consultar en esta revisión (sin contactar sistemas externos ni Azure) | PENDIENTE EXTERNO | Mantener la VM encendida; antes de la evaluación, verificar desde afuera 401 sin credencial y el JSON del contrato |
| 4.1c | Uso sin explicaciones privadas | Guía de integración con configuración, ejemplos, errores y prueba conjunta | [INTEGRACION_GIMNASIO](contracts/INTEGRACION_GIMNASIO.md), [COMUNICACION-GIMNASIO](COMUNICACION-GIMNASIO.md) | Documentación pública en el repositorio | CUMPLE | Ninguna |
| 4.1d | Consecuencias en el negocio del consumidor | El Gimnasio usa la lista para vincular socios y devuelve el uso y los costos de las membresías; Car Cruds los muestra en el informe de Personal | [Memberships](../frontend/src/operator/Staff.tsx), informe `/v1/employees/reports/memberships` | Recepción por HTTP con PostgreSQL real y visualización en navegador (R06) | CUMPLE | Ninguna |
| 4.1e | Aceptación del consumidor | — | [ACUERDO-GIMNASIO](ACUERDO-GIMNASIO.md), [INTEGRACIONES](INTEGRACIONES.md) | Antecedente operativo en Azure: evidencia de `gimnasio-pablo` del período 2026-11. Falta la prueba conjunta desde su backend | PENDIENTE EXTERNO | Ejecutar la [prueba conjunta](contracts/INTEGRACION_GIMNASIO.md#prueba-conjunta) con el equipo del Gimnasio y registrar la evidencia |

### 4.2 Capacidad consumida del Hospital

| # | Requisito | Implementación | Archivos | Evidencias | Estado | Acción |
| --- | --- | --- | --- | --- | --- | --- |
| 4.2a | Integración que respeta el contrato publicado | Turnos para socios 1.0.0, copia fijada a `c0b65f4`; `X-API-Key` privada e `Idempotency-Key` persistida | [octi-turnos-partner-v1](contracts/providers/octi-turnos-partner-v1.openapi.json), [ADR-019](adr/ADR-019-consumo-turnos-socios.md) y [ADR-024](adr/ADR-024-consumo-turnos-ampliado.md) (catálogo, facturación y `OUTSIDE_SCHEDULE`) | Turno real reservado, confirmado, consultado y facturado una vez el 10/11/2026 en Azure ([evidencia](evidence/hospital-live-2026-11-10.json)) | CUMPLE | Ninguna |
| 4.2b | Test de contrato capaz de detectar cambios incompatibles | `TestCarCrudsConsumesUnmodifiedHospitalAppointments` usa el código sin modificar del proveedor (gateway, Turnos, MySQL y RabbitMQ) con claves ficticias; además, pruebas del adaptador rechazan catálogos y cuerpos incompatibles | [contract_test.go](../integration/cliniccontract/contract_test.go), [ci.yml](../.github/workflows/ci.yml) | Aprobado en la CI de `309a443`. Localmente queda omitido, porque descarga el código del proveedor | CUMPLE | Límite: la prueba está fijada a `c0b65f4`. Para detectar una versión nueva del proveedor, actualizar el commit fijado en la CI cuando el Hospital publique un cambio. `422 OUTSIDE_SCHEDULE` (`73e9e28`, posterior al commit fijado) se cubre con pruebas del adaptador, no con esta prueba ([ADR-024](adr/ADR-024-consumo-turnos-ampliado.md)) |
| 4.2c | Incorporación a un flujo importante del consumidor, con consecuencias de negocio | Flujo de Personal: vincular un empleado activo, registrar la intención durable, solicitar el turno, conciliar e informar turnos y costos facturados. Sólo empleados activos pueden iniciar el flujo | [clinic.go](../services/employees/application/clinic.go), [Staff.tsx](../frontend/src/operator/Staff.tsx) | Recorrido B09 e informe clínico | CUMPLE | Riesgo de evaluación: el flujo es de Personal, no de Alquiler (RN-20). Defenderlo como flujo de negocio con consecuencias de costo e informe |
| 4.2d | Llamada desde el microservicio responsable, sin pasar por el frontend ni salir por el gateway propio | Empleados llama al Hospital desde su adaptador con `CLINIC_BASE_URL`; el navegador sólo llama a la API propia | [cmd/employees](../cmd/employees/main.go), [compose.yaml](../compose.yaml) | Ninguna URL del Hospital en `frontend/src`; la evidencia del 10/11 registra la ruta navegador → gateway → Empleados → Hospital | CUMPLE | Ninguna |
| 4.2e | Timeouts, tratamiento de errores y comportamiento visible para el usuario | Timeout de 2 s (100 ms a 5 s); 8 llamadas concurrentes; timeout o 5xx quedan como `unknown` sin reintento automático; mensajes en la interfaz («El hospital no respondió…»; «La conexión con el hospital no está configurada…») | [client.go](../services/employees/adapters/clinic), [COMUNICACION-HOSPITAL](COMUNICACION-HOSPITAL.md) | Pruebas del adaptador con un simulador HTTP: timeout, transporte, 5xx, cuerpo inválido, 429 | CUMPLE | Ninguna |
| 4.2f | Demostrar el comportamiento ante la falla del proveedor en la jornada de fallas controladas | Procedimiento local con proveedor inalcanzable en [GUIA-DEFENSA §8](GUIA-DEFENSA.md#8-falla-controlada-del-proveedor) | — | Validado sólo con simuladores; sin ensayo conjunto con el Hospital | PENDIENTE EXTERNO | Coordinar la jornada con el Hospital, o demostrar localmente con el procedimiento de la guía e indicar que es simulado |

## 5. Las trece decisiones

Cada decisión vigente tiene contexto (C), decisión (D), alternativas (A), justificación (J), consecuencias (Q) y evidencia (E). La columna «Coherencia» compara la decisión con el código actual.

| D | Registro vigente | C | D | A | J | Q | E | Limitaciones | Coherencia | Estado |
| --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
| D1 | [ADR-018](adr/ADR-018-empleados-sin-candidatos.md) sobre [ADR-014](adr/ADR-014-limites-servicios-v2.md) (reemplaza [ADR-001](adr/ADR-001-limites-de-servicios.md)); [ADR-023](adr/ADR-023-retirada-licencias.md) | ✓ | ✓ | ✓ | ✓ | ✓ | Cuatro servicios en ejecución; no hay JOIN entre bases | Licencias retiradas sin aprobación docente | Coherente | CUMPLE |
| D2 | [ADR-002](adr/ADR-002-arquitectura-interna.md) | ✓ | ✓ | ✓ | ✓ | ✓ | Dependencias verificadas por `import` | Flota separa las capas por archivo, no por paquete; Circuit Breaker solo en la caché de Flota (nota del 09/12) | Coherente (nota del 07/12) | CUMPLE |
| D3 | [ADR-018](adr/ADR-018-empleados-sin-candidatos.md) sobre [ADR-015](adr/ADR-015-persistencia-v2.md) (reemplaza [ADR-003](adr/ADR-003-persistencia.md)) | ✓ | ✓ | ✓ | ✓ | ✓ | Integración real con PostgreSQL y MongoDB | Un servidor PostgreSQL con tres bases | Coherente | CUMPLE |
| D4 | [ADR-004](adr/ADR-004-consistencia-concurrencia.md) v0.4 | ✓ | ✓ | ✓ | ✓ | ✓ | 0/960 y 0/480 respuestas 503; prueba de mutación | Una ventana de lectura previa a la transacción, aceptada | Coherente (revisión del 07/12) | CUMPLE |
| D5 | [ADR-016](adr/ADR-016-comunicacion-v2.md) v0.5 (reemplaza [ADR-005](adr/ADR-005-comunicacion.md)) | ✓ | ✓ | ✓ | ✓ | ✓ | 39 comprobaciones de resiliencia del historial | Sin propagación de trazas por AMQP; cola de fallidos del indexador sin alerta ni reproceso (se recupera reindexando) | Coherente (revisión del 07/12) | CUMPLE |
| D6 | [ADR-006](adr/ADR-006-busqueda.md) v0.5 | ✓ | ✓ | ✓ | ✓ | ✓ | Frescura ≤ 1,32 s bajo carga; paginación y orden en vivo | Sin índice sombra | Coherente | CUMPLE |
| D7 | [ADR-007](adr/ADR-007-cache.md) v0.5 | ✓ | ✓ | ✓ | ✓ | ✓ | Comparación fría, caliente y deshabilitada | Marcas de versión sin TTL | Coherente | CUMPLE |
| D8 | [ADR-017](adr/ADR-017-contrato-empleados.md) v0.4 (reemplaza [ADR-008](adr/ADR-008-contrato-propio.md)) | ✓ | ✓ | ✓ | ✓ | ✓ | `checkshared` en vivo; OpenAPI 0.5.0 publicado; práctica de versionado reconstruida desde Git | Aceptación del Gimnasio pendiente; política de versionado propuesta, no acordada | Coherente | CUMPLE |
| D9 | [ADR-024](adr/ADR-024-consumo-turnos-ampliado.md), que reemplaza parcialmente a [ADR-019](adr/ADR-019-consumo-turnos-socios.md) (este reemplaza [ADR-009](adr/ADR-009-consumo-clinica.md)) | ✓ | ✓ | ✓ | ✓ | ✓ | Turno real del 10/11; contrato en CI, incluidos catálogo y facturación | Ensayo de caída conjunto pendiente; `OUTSIDE_SCHEDULE` fuera del contrato fijado | Coherente | CUMPLE |
| D10 | [ADR-010](adr/ADR-010-resiliencia.md) v0.4 (historial completado el 09/12) | ✓ | ✓ | ✓ | ✓ | ✓ | POSTMORTEM; caídas de la base de Clientes; Redis bajo carga | `SOURCE_BUSY` aceptado (0,009 %) | Coherente (revisión del 07/12) | CUMPLE |
| D11 | [ADR-011](adr/ADR-011-observabilidad.md) v0.5 | ✓ | ✓ | ✓ | ✓ | ✓ | Simulacro de alertas; alertas del historial; traza de 7 spans | Sin canal de notificación (decidido) ni alerta de retraso del índice | Coherente (objetivos y alertas del 07/12) | CUMPLE |
| D12 | [ADR-012](adr/ADR-012-balanceo-carga.md) v0.5 | ✓ | ✓ | ✓ | ✓ | ✓ | Retirada y recuperación; paneles por réplica | Detección pasiva | Coherente | CUMPLE |
| D13 | [ADR-013](adr/ADR-013-capacidad-costos.md) v0.8 | ✓ | ✓ | ✓ | ✓ | ✓ | Carga de 1 a 128 trabajadores con límite 64 y 256 | Costo y capacidad de la VM de Azure no registrados (los datos necesarios se enumeran en la revisión del 09/12); estimación de AWS conservada como antecedente | Coherente (revisión del 07/12) | CUMPLE |

Revisión especial. **ADR-004** tiene la revisión del 07/12 sobre la serialización por vehículo. La nota del equipo sobre la verificación HTTP + PostgreSQL de `c3b50af` se incorporó con una aclaración fechada: el 503 por deadlock que registra ya no está vigente desde `cf33f02`. **ADR-016** registra los reintentos diferidos, la cola de fallidos con motivo y el reproceso, y marca como resuelta la brecha de la nota anterior. La historia de los reemplazos se conserva: ADR-001, 003, 005, 008, 009, 014 y 015 siguen en el repositorio, con su sucesor indicado en el [índice](adr/README.md#registros-reemplazados).

## 6. Hitos y entregables

| # | Entregable | Evidencia | Estado |
| --- | --- | --- | --- |
| 6.1 | Integrantes, dominio aprobado y repositorio accesible | [ENTREGA-1](ENTREGA-1.md) (controles confirmados el 11/10); repositorio público | CUMPLE |
| 6.2 | Entrega 1: README, alcance y ARCHITECTURE; diagramas de contexto y contenedores; límites y datos; capacidad propia; estructura inicial; D1 y D8 más versiones iniciales de D3 y D5 | Primeras versiones del 07/10/2026 (`ade372c`): README, SPEC, ARCHITECTURE, ADR-001/003/005/008, contrato y mock; [ENTREGA-1](ENTREGA-1.md) | CUMPLE |
| 6.3 | Entrega 2: servicio operativo y funcionalidad compartida; almacenamiento; logs correlacionados y primera traza; D2, D6, D7, D9, D10, D12 y D13; validación de D1, D3 y D5; primera versión de D11 | ADR creados el 10/10; traza del 14/10; [ENTREGA-2](ENTREGA-2.md) | CUMPLE |

**Presentación grupal (página 8)**

| # | Entregable | Evidencia vigente | Estado |
| --- | --- | --- | --- |
| PG-1 | Frontend completo, desde el ingreso hasta la funcionalidad compartida | 2.2 | CUMPLE |
| PG-2 | Punto de entrada único con autenticación, direccionamiento y control de tráfico | Gateway: JWT y Bearer verificados, enrutamiento por prefijo y admisión de 64 en vuelo (72 comprobaciones de seguridad) | CUMPLE |
| PG-3 | Al menos tres servicios operativos | 2.1 | CUMPLE |
| PG-4 | Capacidad propia desplegada en la nube y accesible por URL pública | Azure, 11/11/2026 (4.1b) | CUMPLE (con la versión `309a443`) |
| PG-5 | Capacidad del proveedor incorporada al flujo principal | 4.2c | CUMPLE |
| PG-6 | Al menos dos tipos de almacenamiento integrados al flujo | 2.8 | CUMPLE |
| PG-7 | Caché en un flujo de lectura con medición comparativa antes y después | 2.7 | CUMPLE |
| PG-8 | Dos estilos o patrones de arquitectura interna reconocibles | 2.1 | CUMPLE |
| PG-9 | Evento publicado y consumido, con consumidor idempotente y tratamiento de no procesables | 2.5b | CUMPLE |
| PG-10 | Búsqueda indexada con paginación, filtros, orden y actualización o reconstrucción del índice | 2.6 | CUMPLE |
| PG-11 | Verificación de las decisiones con evidencia del sistema | Sección 5 y [auditoría final](AUDITORIA-FINAL.md) | CUMPLE |
| PG-12 | Limitaciones conocidas y deuda técnica en ARCHITECTURE | 3.7 | CUMPLE |

**Defensa individual (páginas 8 y 9)**

| # | Entregable | Evidencia vigente | Estado |
| --- | --- | --- | --- |
| DI-1 | Operación crítica con las garantías de consistencia y concurrencia definidas | 1.2 y D4 | CUMPLE |
| DI-2 | Tests unitarios y un test de integración contra una dependencia real | 2.11a y 2.11b | CUMPLE |
| DI-3 | Test de contrato sobre la capacidad consumida | 4.2b | CUMPLE |
| DI-4 | Balanceo operativo con verificación de disponibilidad y distribución | 2.3 | CUMPLE |
| DI-5 | Simulación de la caída de una dependencia propia, del proveedor o de ambas | Dependencia propia: POSTMORTEM y §15 de la auditoría; proveedor: sólo simulado (4.2f) | CUMPLE (con dependencia propia) |
| DI-6 | Test de carga con resultados, análisis de capacidad y límite principal | 2.11c y D13 | CUMPLE |
| DI-7 | Comportamiento documentado ante la caída de cada dependencia relevante y al menos un mecanismo de protección | D10 y 2.9 | CUMPLE |
| DI-8 | Logs, métricas y trazas completos, con el tablero y la alerta de la presentación | 2.10 y D11 | CUMPLE |
| DI-9 | Caída controlada realizada como ensayo y su POSTMORTEM | 3.6 | CUMPLE |

## 7. Bonus

| # | Requisito | Situación | Estado |
| --- | --- | --- | --- |
| 7 | Hasta dos desafíos anunciados en la Entrega 2 | No hay anuncio de bonus en la documentación de la Entrega 2. Los recorridos de navegador de `scripts/ui-review` no se presentan como bonus | NO APLICA |

## Cobertura de pruebas

Medida el 07/12/2026 con las dependencias reales del entorno aislado ([detalle](evidence/cumplimiento-2026-12-07/cobertura-backend.json)). La suite dio 262 PASS, 0 FAIL y 1 SKIP. La cobertura cruzada cuenta una sentencia como cubierta si la ejecuta cualquier prueba del módulo.

| Servicio o módulo | Cobertura cruzada |
| --- | --- |
| Empleados | 83,3 % (dominio 96,8 %, aplicación 80,7 %, adaptador del Hospital 95,0 %) |
| Clientes | 67,8 % (negocio 66,7 %, datos 74,5 %) |
| Alquileres | 58,9 % (dominio 95,8 %, aplicación 68,8 %, PostgreSQL 76,4 %, mensajería 12,8 %) |
| Flota | 48,7 % |
| `internal/` | 59,5 % |
| **Total** | **66,4 %** (2408 de 3626 sentencias) |

**Frontend.** La cobertura se midió el 07/12/2026 con `@vitest/coverage-v8` 5.1.0 (`cd frontend && npm run coverage`; [detalle por archivo](evidence/cumplimiento-2026-12-07/cobertura-frontend.json)). La medición inicial mostró dos reglas críticas del operador sin cubrir:

- la referencia idempotente de la reserva operativa (`Booking.tsx`, 40 %);
- el cambio de rol con rol esperado y protección del último administrador (`Accounts.tsx`, 4 %).

Se agregaron 7 pruebas en `Booking.test.tsx` y `Accounts.test.tsx`. Cuatro mutaciones del código las hicieron fallar, y el código quedó restaurado. No se modificó código de producción ni criterios de aceptación.

| Métrica | Antes | Después |
| --- | --- | --- |
| Sentencias | 71,87 % (1127/1568) | **75,63 %** (1186/1568) |
| Ramas | 72,20 % (1148/1590) | **74,96 %** (1192/1590) |
| Funciones | 70,52 % (323/458) | **73,79 %** (338/458) |
| Líneas | 73,18 % (1056/1443) | **77,26 %** (1115/1443) |
| Pruebas | 81 aprobadas, 2 omitidas | 88 aprobadas, 2 omitidas, 0 fallidas |

| Archivo | Líneas | Sentencias | Funciones | Ramas |
| --- | --- | --- | --- | --- |
| `domain.ts`, `api.ts` | 100 % | 100 % y 95,2 % | 100 % y 85,7 % | 100 % y 78,7 % |
| `AccountPortal.tsx` | 88,0 % | 85,6 % | 90,9 % | 80,8 % |
| `App.tsx` (catálogo, reserva del cliente, Mis alquileres) | 79,3 % | 78,0 % | 77,1 % | 74,7 % |
| `operator/shared.tsx` | 100 % | 93,8 % | 100 % | 89,1 % |
| `operator/OperatorApp.tsx` | 87,5 % | 87,9 % | 85,7 % | 80,0 % |
| `operator/Accounts.tsx` | 4,2 → **91,7 %** | 4,2 → **91,7 %** | 0 → **77,8 %** | 0 → **89,5 %** |
| `operator/Booking.tsx` | 40 → **80 %** | 40 → **78 %** | 40 → **72 %** | 43 → **68 %** |
| `operator/Staff.tsx` | 80,4 % | 78,2 % | 77,7 % | 74,9 % |
| `operator/Vehicles.tsx` | 60,7 % | 59,5 % | 51,2 % | 76,7 % |
| `operator/Rentals.tsx` | 58,7 % | 57,9 % | 56,1 % | 65,2 % |
| `operator/Customers.tsx` | 49,3 % | 48,1 % | 36,4 % | 42,1 % |
| `main.tsx` (arranque) | 0 % | 0 % | — | — |

Lo que sigue sin cubrir en `Vehicles`, `Rentals` y `Customers` son ramas de error y de paginación. Sus reglas de versión, tarifa en centavos, retiro y devolución tienen pruebas en `OperatorApp.test.tsx`.

## Pendientes técnicos (bloque 7)

| Tema | Resultado |
| --- | --- |
| Scripts que requieren PowerShell 7 | **Resuelto.** Se instaló PowerShell 7.7.0 desde la fuente oficial (`winget`, paquete `Microsoft.PowerShell` firmado por Microsoft); Windows PowerShell 5.1 se conserva. Ambos scripts se ejecutaron contra el proyecto aislado y dieron PASS sin correcciones. `verify-resilience.ps1`: 11 pasos y 4 dependencias restauradas ([evidencia](evidence/cumplimiento-2026-12-07/ps7-verify-resilience-aislado.json)). `measure-cache.ps1`: en caliente, 100 % de aciertos y 0 lecturas a MongoDB; sin Redis, todas las respuestas 200 desde MongoDB ([evidencia](evidence/cumplimiento-2026-12-07/ps7-measure-cache-aislado.json)) |
| `503 SOURCE_BUSY` | Se conserva el cupo de 32 lecturas por réplica; justificación y alternativas en [ADR-010](adr/ADR-010-resiliencia.md#revisión--7-de-diciembre-de-2026-cupo-de-lectura-de-flota-source_busy) |
| Canal externo de alertas | No requerido por el enunciado; no se agrega ([ADR-011](adr/ADR-011-observabilidad.md#revisión--7-de-diciembre-de-2026-objetivos-de-servicio-y-criterios-de-alerta)) |
| Cambios locales del equipo | **Incorporados** con autorización: la nota de ADR-004, [CONCURRENCIA-CONSISTENCIA-IDEMPOTENCIA](CONCURRENCIA-CONSISTENCIA-IDEMPOTENCIA.md), [DEMO-EXAMEN-CONSISTENCIA](DEMO-EXAMEN-CONSISTENCIA.md), `SQL-DEMO-CONSISTENCIA.sql`, cuatro evidencias históricas y `scripts/check-consistency.py`. Primero se commitearon sin cambios y después se agregaron aclaraciones fechadas: el 503 por deadlock de `c3b50af` ya no está vigente. La repetición sobre la versión actual dio 29/29 PASS sin ningún 503 en las carreras ([evidencia](evidence/consistencia-http-postgresql-2026-12-07-cf33f02.json)) |
| Secretos | 0 en archivos versionados y en las evidencias nuevas (2.12d) |
| Azure | Procedimiento de actualización preparado, no ejecutado: [DESPLIEGUE §6.J](DESPLIEGUE.md#j-actualizar-la-vm-a-la-revisión-final-de-la-rama-featureauth-security-improvements-preparado-no-ejecutado) |
| Cobertura del frontend | **Medida:** 75,6 % de sentencias y 77,3 % de líneas, con 7 pruebas nuevas sobre reglas críticas ([Cobertura de pruebas](#cobertura-de-pruebas)) |

## Acciones para la entrega

1. **Equipo:** revisar esta rama mediante pull request, aprobarla e integrarla en `main`, y verificar que la CI (backend con el contrato del Hospital, y frontend) quede en verde.
2. **Cátedra:** confirmar la retirada de licencias de conducir (1.3) antes de integrarla.
3. **Azure:** aplicar [DESPLIEGUE §6.J](DESPLIEGUE.md#j-actualizar-la-vm-a-la-revisión-final-de-la-rama-featureauth-security-improvements-preparado-no-ejecutado) con el commit aprobado, y mantener la VM hasta el final de la evaluación (4.1b).
4. **Gimnasio:** ejecutar y registrar la prueba conjunta desde su backend (4.1e).
5. **Hospital:** acordar la jornada de falla controlada o presentar la demostración simulada como tal (4.2f).
6. **Realizado el 07/12:** los scripts de PowerShell 7 se ejecutaron y la cobertura del frontend se midió (ver [Pendientes técnicos](#pendientes-técnicos-bloque-7)).
