# Estado de implementación de la entrega 2

> **Estado vigente — 09/12/2026:** este documento conserva el corte de la entrega 2. Las notas del 07/12 registran la auditoría final de la rama `feature/auth-security-improvements`. Algunos pendientes de este documento ya se cumplieron:
>
> - **Hospital:** URL, clave privada y catálogo de médicos están disponibles desde el 10/11/2026, cuando se registró un turno real ([evidencia](evidence/hospital-live-2026-11-10.json)). [ADR-024](adr/ADR-024-consumo-turnos-ampliado.md) agrega catálogo, facturación y el rechazo `OUTSIDE_SCHEDULE` a lo decidido en [ADR-019](adr/ADR-019-consumo-turnos-socios.md).
> - **Próximos pasos 3 y 4:** la interfaz web, Prometheus/Grafana, la publicación en Azure y la comparación de caché fría y deshabilitada ya están hechas ([ARCHITECTURE §9](ARCHITECTURE.md#9-limitaciones-conocidas-y-deuda-técnica-aceptada)).
>
> Siguen pendientes la aceptación del Gimnasio desde su backend, la aceptación formal y el ensayo conjunto con el Hospital, y la indicación médica externa.

> **Auditoría final — 07/12/2026:** sobre `c3b50af`, la [auditoría final](AUDITORIA-FINAL.md) aprobó smoke, seguridad, concurrencia, idempotencia, mensajería, frescura, caché y regresión (`go test -race` 251 PASS con dependencias reales; Vitest 81 PASS). Corrigió una cascada de deadlocks en reservas concurrentes, validada sólo en el entorno aislado, y dejó abierta la pérdida de historial ante una demora del consumidor.

> **Correcciones autorizadas — 07/12/2026:** el historial de Clientes reintenta ahora con esperas diferidas (5 s a 5 min, ≈ 9 min), conserva en la cola de fallidos los eventos con su motivo, alerta en Prometheus/Grafana y se reprocesa con `cmd/historyreplay`. Las herramientas de prueba apuntan al proyecto Compose elegido. Alquileres (agenda por vehículo) y Clientes se redesplegaron en `cc-own-rentals` en `7cc7d6a`, conservando datos y demás contenedores. Ver [auditoría final, §15](AUDITORIA-FINAL.md#15-correcciones-autorizadas-del-7-de-diciembre).

> **Actualización — entrega 3, 09/11/2026:** el frontend (cliente, operador y personal), la entrada pública con Caddy, el circuit breaker de la caché, Prometheus/Grafana y la CI ampliada se documentan en [ENTREGA-3](ENTREGA-3.md) y [ARCHITECTURE](ARCHITECTURE.md). El corte siguiente describe la base de la entrega 2.

> **Corte vigente — 08/11/2026:** `main` en `19c4e06` incluye PR #5 y #6. La [revisión actual](REVISION-E2-2026-11-08.md) aprobó 155 pruebas/subpruebas propias con dependencias reales y carreras, sin omisiones ni fallos; smoke de 67 solicitudes, checkshared, contrato aislado del hospital y nueva traza de siete spans satisfactorios. La CI de esa revisión falló en el arranque de MongoDB 8 (la entrega 3 lo evita con MongoDB 7.0 en [compose.ci.yaml](../compose.ci.yaml); ver [ENTREGA-3](ENTREGA-3.md)) y la operación conjunta externa sigue pendiente. [PENDIENTES-E2](PENDIENTES-E2.md) concentra las condiciones de cierre. Los cortes fechados siguientes conservan su evidencia histórica y no sustituyen este estado.

> **Documentación posterior a E2 — 28/10/2026:** [API.md](API.md) y el visor Swagger local (`go run ./cmd/apidocs`) reúnen 34 operaciones HTTP implementadas: 32 de negocio y 2 técnicas comunes. Se agregan contratos de Clientes, Flota y operación técnica y se completan ejemplos y explicaciones de los contratos propios existentes, sin cambiar sus versiones funcionales ni las copias históricas/del proveedor. La validación local aprobó estructura OpenAPI, referencias, cobertura de rutas y 218 ejemplos; los recursos oficiales de Swagger UI 5.34.0 se verificaron por integridad. La suite propia `go test -race -count=1 -timeout 120s ./...` y `go vet ./...` finalizaron satisfactoriamente en Windows; las pruebas condicionadas por dependencias externas no configuradas se omiten y no acreditan integración real. Docker no estaba iniciado. El visor se comprobó en navegador con los seis contratos. Esta ampliación documental no constituye frontend de negocio, despliegue público ni aceptación externa.

> **Adaptación clínica — 23/10/2026:** [ADR-019](adr/ADR-019-consumo-turnos-socios.md) adapta el flujo existente al contrato Turnos para socios 1.0.0 fijado a `c0b65f4`: autenticación, idempotencia/procedencia persistidas, recuperación explícita, espera durable y códigos operativos desconocidos. Nuevas acciones y reintentos que puedan crear exigen empleado activo; evidencia anterior de inactivos y registros históricos se conservan. API administrativa clínica 0.3.0, personal/gimnasio 0.3.0 sin cambio. El corte local Windows ejecutó `go test -count=1 -json -timeout 120s ./...`: **127 pruebas/subpruebas aprobadas, 29 omitidas y ninguna fallida**; `go vet ./...` y pruebas/análisis del mock histórico satisfactorios. Las omisiones corresponden a dependencias reales no configuradas; con `CGO_ENABLED=0`, sin GCC ni Docker, no se verificaron detector de carreras, persistencia/concurrencia SQL ni gateway original. La suite de contrato compiló; su ejecución y las pruebas reales quedan para CI y no se presentan como aprobadas. Ninguna cifra histórica acredita socios 1.0.0. URL compartida, clave, pacientes reales, condiciones económicas y aceptación conjunta permanecen pendientes.

> **Corte anterior de alcance — 23/10/2026:** [ADR-018](adr/ADR-018-empleados-sin-candidatos.md) limitó el servicio a empleados registrados y exigió empleado activo para nuevo vínculo, intención y primer envío; preservó historia y seguimiento de inactivos. Ese corte local obtuvo 107 pruebas/subpruebas aprobadas, 20 omitidas y ninguna fallida, Go 1.26.4 Windows sin detector de carreras, con análisis estático satisfactorio. Esos resultados no verifican ADR-019; la nota anterior presenta el corte de adaptación actual. El cuerpo siguiente conserva los resultados originales del 13/14/22 de octubre con sus límites.

| Campo | Valor |
| --- | --- |
| Versión documental | 0.5 |
| Fecha de corte vigente | 8 de noviembre de 2026 (entrega 2); notas posteriores hasta el 9 de diciembre de 2026; evidencia histórica fechada por ensayo |
| Base evaluada | `main`, `19c4e06`; PR #3, #5 y #6 integrados |
| Estado | Backend propio verificado en entorno local; aceptación e integración externas pendientes |
| Hito | Entrega 2 — 23 de octubre de 2026 |

## 1. Componentes disponibles

Clientes y Flota aplican una organización por capas; Alquileres y Empleados separan dominio, aplicación y adaptadores mediante arquitectura hexagonal. Clientes, Alquileres y Empleados utilizan bases PostgreSQL y credenciales propias. Flota persiste documentos versionados en MongoDB.

El gateway autentica aplicaciones, encamina llamadas y limita concurrencia. NGINX distribuye solicitudes internas entre `fleet-a` y `fleet-b`. Redis almacena fichas exploratorias; Solr ofrece búsqueda derivada. RabbitMQ transporta cambios de vehículos y finalizaciones de alquiler mediante outbox y consumidores idempotentes. Jaeger recibe las trazas HTTP instrumentadas.

Empleados administra exclusivamente personal registrado, membresías y seguimiento administrativo de turnos. La lista activa pública para consumidores autorizados contiene exclusivamente `employeeId` y `displayName`, con paginación y conteo dentro de la misma instantánea de PostgreSQL. Es una API propia provisional, todavía sin aceptación ni acceso público acordados con el gimnasio.

Actualización del 22 de octubre: Car Cruds dispone de recepción HTTP propia de membresías, uso y gastos del gimnasio, persistencia con historia y deduplicación e informe administrativo por período y moneda. [COMUNICACION-GIMNASIO](COMUNICACION-GIMNASIO.md) describe el contrato propio 0.3.0 y sus límites; la versión 0.2.0 corresponde al corte histórico del 22 de octubre. Se retiró el alta saliente al gimnasio por no corresponder al diseño original. La aceptación bilateral, el consumo real y el despliegue público permanecen pendientes; no se modificó el proyecto del gimnasio.

Hospital, estado vigente: [COMUNICACION-HOSPITAL](COMUNICACION-HOSPITAL.md) describe el adaptador autenticado de Turnos para socios 1.0.0, con intención durable, idempotencia, recuperación y consulta. La prueba contra gateway y Turnos originales en `c0b65f4` aprobó en laboratorio el 8 de noviembre. El contrato y el adaptador ya están disponibles; faltan URL, clave privada, pacientes habilitados, médicos y aceptación conjunta para operación real. 09/12: URL, clave y médicos están disponibles desde el 10/11 y hay un turno real registrado ([ADR-024](adr/ADR-024-consumo-turnos-ampliado.md)). Siguen pendientes los pacientes reales y la aceptación conjunta. El adaptador sobre rutas internas del 22 de octubre es histórico.

En este corte la interfaz web permanecía pendiente; la entrega 3 agrega el frontend del alquiler y el panel del operador ([ENTREGA-3](ENTREGA-3.md)), mientras la interfaz de personal sigue pendiente. El endpoint general de estado conserva `503 NOT_CONFIGURED` porque no acredita acuerdos ni conexión externa; cada flujo utiliza sus rutas específicas y muestra solo evidencia verificada y faltantes. El mock histórico de alquileres continúa en su módulo independiente.

## 2. Evidencia histórica de octubre

La evidencia vigente de noviembre se enlaza al inicio y en [EVIDENCIA-E2](EVIDENCIA-E2.md). La tabla siguiente conserva las mediciones originales.

| Evidencia | Fecha | Resultado y alcance |
| --- | --- | --- |
| Construcción y arranque Docker Compose | 13–14 de octubre | Construcción y `up --wait` satisfactorios; componentes propios saludables |
| [Suite y análisis estático](evidence/tests-summary.json) | 14 de octubre | Go 1.26.1; `go test -race -count=1 -v ./cmd/... ./internal/... ./services/...`: 60 pruebas aprobadas, ninguna omitida; `go vet`: salida 0 |
| Dependencias reales de la suite | 14 de octubre | PostgreSQL, MongoDB, Redis y Solr configurados mediante `TEST_*`; recursos de prueba aislados |
| [Recorrido del conjunto](evidence/integration-summary.json) | 13 de octubre | `go run ./cmd/smoke -history`: salida 0, 75 solicitudes y limpieza satisfactoria |
| [Persistencia y reconstrucción](evidence/runtime-persistence.json) | 14 de octubre | Reserva `COMPLETED` y empleado inactivo conservados tras reiniciar Clientes, Empleados y Alquileres; reindexación aceptada y comparación posterior de dos vehículos activos idéntica en fuente e índice |
| Recorrido final del backend corregido | 14 de octubre | Revisión `8327268`; `go run ./cmd/smoke -history`: salida 0, 78 solicitudes y limpieza satisfactoria; ejecución `10ead0c0c22142bc968ec9e8ef55cb60` |
| [Traza distribuida](evidence/trace-reservation.json) | 13 de octubre | Exportación real de Jaeger: siete spans con relaciones padre e hijo, abarcando gateway, Alquileres, Clientes y una réplica de Flota |
| [Fallas y recuperación](evidence/resilience.json) | 14 de octubre | Ensayo PASS de réplica B, Redis, RabbitMQ y Solr; errores iniciales explícitos, restauración y limpieza verificadas |
| [Mensaje incompatible](evidence/message-failure.json) | 14 de octubre | Rechazo y enrutamiento a cola de fallidos; sólo mensaje propio inspeccionado/confirmado |
| [Carga de disponibilidad](evidence/load-availability.json) | 14 de octubre | Cinco etapas; 64 trabajadores: 1471,16 éxitos/s; 128: 68,2 % de 503 por admisión, límite y alternativa registrados en D13 |
| Corrección posterior de Redis — prueba focal | 14 de octubre | Error de transporte separado de miss; una lectura fuente y ningún Put tras Get fallido; miss normal escribe una vez; TCP silencioso 76,0772 ms con contexto de 75 ms; detector de carreras y vet satisfactorios |
| [Comparación de caché](evidence/cache-metrics.json) | 14 de octubre | Caliente: 8461 hits y cero lecturas de ficha MongoDB; fallback: 7395 errores Redis y lecturas fuente; todas las respuestas 200, sin mejora universal de latencia |
| Presión de Redis aislado | 14 de octubre | Prueba focal con `volatile-lru`: 69 expulsiones; marca V2 sin TTL conservada, llenado atrasado V1 rechazado y ficha V2 utilizable |

La suite final y el nuevo recorrido se ejecutaron después de la corrección Redis y la reconstrucción del entorno, sobre la revisión `8327268`. Las pruebas de presión utilizaron además `TEST_REDIS_EVICTION_ADDR` y `TEST_REDIS_EVICTION_PASSWORD`, con Redis separado. El recorrido anterior de 75 solicitudes y la traza del 13 de octubre se conservan como antecedentes.

El recorrido verifica respuestas `401/403`, permisos de gimnasio y cliente, ambas réplicas de Flota, actualización de caché/búsqueda, idempotencia y cancelación persistentes. Dos reservas concurrentes produjeron una confirmación `201` y un conflicto `409`. Retiro y devolución resultaron repetibles; `RentalCompleted` terminó publicado en outbox y aplicado una sola vez en inbox/historial de Clientes.

La actualización de Solr se observó en 1265 ms **desde el primer sondeo**. Ese intervalo no mide desde el commit de MongoDB y no acredita el objetivo de frescura extremo a extremo de D6.

El recorrido final de 78 solicitudes volvió a confirmar un único `RentalCompleted` aplicado; se observó en 1712 ms desde el primer sondeo. Ese intervalo no mide desde commit ni establece un SLO sostenido.

La operación trazada del 13 de octubre utilizó request ID `7ec72466-c00a-4141-a4c5-69a21f5f7f3b` y trace ID `8a9219ca06093073a628894ecb11b1a8`, presentes en los registros de los cuatro servicios. Esta evidencia corresponde al recorrido HTTP; la propagación de contexto de traza por mensajes RabbitMQ sigue pendiente.

## 3. Garantías y límites de implementación

- Alquileres conserva agenda e idempotencia en PostgreSQL; utiliza exclusión de períodos y un único alquiler activo por vehículo. La devolución y su evento pendiente se guardan en una transacción local.
- Flota confirma documento y evento pendiente mediante outbox embebido acotado. El índice se actualiza ante cambios; la reconstrucción inicial vuelve a encolar la fuente en el mismo core. El índice sombra con intercambio controlado permanece como mejora prevista.
- La cotización autoritativa omite caché y búsqueda. La caída de Redis admite fallback a MongoDB con espera y concurrencia acotadas.
- Las fichas Redis tienen TTL; las marcas de versión no lo tienen. `volatile-lru` permite expulsar fichas sin expulsar esas marcas. El rechazo de un llenado atrasado presupone invalidación exitosa y conservación de los datos de Redis; una pérdida o vaciado de Redis elimina esa garantía. Las marcas crecen con los vehículos retenidos: debe planificarse su limpieza. Al agotarse memoria, el error conduce a fallback, sin convertir Redis en autoridad.
- Se implementaron deadlines, límites de concurrencia, pools, outbox y colas de fallidos. Las fallas controladas y su [postmortem](POSTMORTEM.md) están registrados; Circuit Breaker y alertas operativas siguen pendientes.
- Las métricas están instrumentadas y disponibles internamente. No se incluyeron un colector Prometheus, tableros ni alertas.
- Dos réplicas de Flota y detección pasiva NGINX no acreditan alta disponibilidad: gateway, balanceador y almacenes compartidos siguen siendo puntos únicos de falla.
- Los tokens identifican aplicaciones de laboratorio. La gestión de cuentas personales y el despliegue HTTPS público no están incluidos en esta verificación.

## 4. Reproducción

```powershell
go run ./cmd/devsetup
docker compose up -d --build --wait --wait-timeout 300
go run ./cmd/smoke -history
```

La configuración local se mantiene en `.env`, fuera de Git. Las pruebas contra almacenes requieren variables `TEST_*` explícitas; omitirlas produce omisiones que no deben contabilizarse como integración. Consultar las guías de [Clientes](../services/customers/README.md), [Flota](../services/fleet/README.md), [Alquileres](../services/rentals/README.md), [Empleados](../services/employees/README.md) y [smoke](../cmd/smoke/README.md).

El [workflow](../.github/workflows/ci.yml) separa pruebas unitarias/análisis y un trabajo Compose con suite real sin omisiones, Redis de presión dedicado y smoke del historial. Ambos trabajos aprobaron en GitHub Actions sobre la revisión `11d475c` el 14 de octubre de 2026 ([ejecución 38509003244](https://github.com/Gerpeirone/Car-Cruds/actions/runs/38509003244), PR #2). La ejecución previa sobre `a7a9f97` falló y motivó la corrección de deadlines Redis en Linux.

La publicación de la lista para el gimnasio se prepara en [DESPLIEGUE](DESPLIEGUE.md): VM única con Caddy y HTTPS delante del gateway. La VM y la URL pública siguen pendientes.

## 5. Pendientes de cierre

La [revisión de cierre del 15 de octubre](REVISION-E2-2026-10-15.md) registra los cambios posteriores a este corte: validación remota de reservas fuera de transacción, verificador de la lista propia y correcciones del despliegue. Sus pruebas y limitaciones se presentan por separado de la evidencia del 13/14 de octubre.

1. Acordar población, identificadores, contrato, credenciales y acceso de la lista con el gimnasio; comprobar su consumo real y mantener la capacidad accesible durante la evaluación.
2. Acordar la devolución del gimnasio y recibir acceso/datos operativos del hospital. Recepción de gastos, solicitud y consulta de turnos ya están implementadas; la indicación externa de necesidad médica requiere una capacidad del hospital aún no publicada. Ver [PENDIENTES-E2](PENDIENTES-E2.md).
3. Ampliar los ensayos locales de fallas/carga y la comparación de caché (fría y sin dependencia), validar la alternativa de escala y completar retención, alertas y operación conforme D10/D12/D13.
4. Completar interfaz web, observabilidad operativa y condiciones de publicación cloud. Revisar la cobertura de las historias con el equipo y presentar la propuesta mediante pull request.
5. Obtener aprobación antes de integrar en `main`; la verificación local no equivale a aceptación del consumidor ni de la cátedra.

Esta sección se actualiza a medida que se incorporan informes reales. El control académico está en [ENTREGA-2](ENTREGA-2.md); [EVIDENCIA-E2](EVIDENCIA-E2.md) enlaza informes y comandos.
