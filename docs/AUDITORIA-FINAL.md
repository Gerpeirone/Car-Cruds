# Auditoría técnica final

| Campo | Valor |
| --- | --- |
| Fecha | 7 de diciembre de 2026 |
| Rama | `feature/auth-security-improvements` |
| Revisión base | `c3b50af` (fix: correct rental routes, outage sessions and vehicle feedback) |
| Entorno principal | Proyecto Docker `cc-own-rentals`: gateway `127.0.0.1:64591`, frontend `127.0.0.1:64592`, PostgreSQL `127.0.0.1:59100`, Grafana `3000`, Prometheus `9090`, Jaeger `64590` |
| Entorno aislado | Proyecto Docker `cc-final-audit-20261207`, construido con `git archive HEAD` en `tmp/final-audit-20261207`, `.env` propio generado por `cmd/devsetup` y puertos efímeros de loopback |
| Plataforma | Windows 11, Docker Desktop, Go 1.26.1, Node/Vitest 5.1.0; generador de carga y servicios en el mismo equipo |
| Evidencia | [evidence/auditoria-final-2026-12-07](evidence/auditoria-final-2026-12-07/) |

## 1. Resumen ejecutivo

Se ejecutaron las catorce verificaciones pendientes. El smoke integral con historial, la seguridad de las API, la concurrencia y la idempotencia por HTTP, el outbox/inbox con entregas repetidas, el historial único por devolución, la frescura de Solr bajo carga, la comparación de caché y las suites de regresión aprobaron con evidencia real.

La auditoría encontró dos defectos reales y una prueba desactualizada:

1. **Corregido — cascada de deadlocks en reservas concurrentes.** Con 32 solicitudes simultáneas sobre el mismo vehículo y período, PostgreSQL formaba ciclos de deadlock entre inserciones verificadas por la restricción GiST `rental_no_overlap` y los resolvía de a uno por `deadlock_timeout` (1 s). En una de cada diez rondas la cola superaba el plazo de 5 s: las 32 solicitudes, incluida la ganadora, recibían 503. No hubo doble reserva, pero un conflicto de negocio se informaba como indisponibilidad. Se serializaron por vehículo las inserciones en la agenda con un advisory lock transaccional. Después de la corrección: 0 respuestas 503 en 960 solicitudes.
2. **Abierto, requiere decisión del equipo — pérdida silenciosa de historial ante una demora de almacenamiento.** Si el almacenamiento de Clientes queda bloqueado unos 5 s mientras llega `RentalCompleted.v1`, el consumidor agota tres intentos de 1 s y envía el mensaje a la DLQ. El outbox figura publicado y el historial no se escribe. El comportamiento coincide con ADR-016 (reintentos acotados y luego cola de fallidos), pero el reproceso y la alerta previstos no existen. No se modificó por implicar un cambio de política documentada.
3. **Corregido — prueba "live" del panel del operador desactualizada.** `c3b50af` amplió el mensaje "Vehículo registrado." y actualizó el test unitario, pero no la prueba opcional contra servicios reales, que se omite por defecto.

Los 503 bajo sobrecarga provienen del bulkhead del gateway con `GATEWAY_MAX_IN_FLIGHT=64`. Los 503 durante la caída de Redis provienen del bulkhead de lecturas a MongoDB de Flota (32 por réplica) con reparto round-robin. Ambos son rechazos explícitos de diseño, no fallas.

El stack en vivo `cc-own-rentals` no se modificó: continúa en `c3b50af` y no incluye la corrección de la agenda, validada únicamente en el entorno aislado. Las integraciones reales con Hospital y Gimnasio no se contactaron.

## 2. Tabla de pruebas ejecutadas en esta auditoría

Estados: **PASS** aprobado con ejecución real; **FAIL** falla real reproducida; **SKIP** omitido con motivo; **PENDIENTE** no ejecutable sin decisión o acceso externo.

| # | Prueba | Entorno | Estado | Resultado principal | Evidencia |
| --- | --- | --- | --- | --- | --- |
| 1 | Smoke integral `cmd/smoke -history` | En vivo | PASS | 79 solicitudes, salida 0; frescura alta/modificación/baja 1503/1297/1077 ms; `RentalCompleted` con outbox publicado e historial único en 1378 ms | [live-smoke-history.txt](evidence/auditoria-final-2026-12-07/live-smoke-history.txt) |
| 1b | Smoke integral con la corrección | Aislado | PASS | 79 solicitudes, salida 0 | [aislado-smoke-history-corregido.txt](evidence/auditoria-final-2026-12-07/aislado-smoke-history-corregido.txt) |
| 2 | Concurrencia HTTP por gateway, 5 rondas × 16 | En vivo | PASS | Cada ronda 1×201 y 15×409 `VEHICLE_UNAVAILABLE`; SQL: 1 reserva y 1 agenda ocupada; 0 respuestas 503; vehículos distintos 4×201; reserva contra mantenimiento 1×201 y 1×409 | [live-funcional-seguridad-concurrencia.json](evidence/auditoria-final-2026-12-07/live-funcional-seguridad-concurrencia.json) |
| 2b | Concurrencia HTTP, 10 rondas × 32, revisión `c3b50af` | Aislado | FAIL | 2 corridas: en una ronda de cada corrida las 32 solicitudes recibieron 503 (`DEPENDENCY_UNAVAILABLE`/`SERVICE_UNAVAILABLE`); 64 de 640 en total. El reintento con la misma clave resolvió 1×201 y 31×409 | [antes-1](evidence/auditoria-final-2026-12-07/aislado-carrera-32-antes-1.json), [antes-2](evidence/auditoria-final-2026-12-07/aislado-carrera-32-antes-2.json) |
| 2c | Concurrencia HTTP, 10 rondas × 32, con corrección | Aislado | PASS | 3 corridas: 0 respuestas 503 en 960; 1×201 y 31×409 en cada ronda; 0 deadlocks en PostgreSQL desde el arranque del servicio corregido | [después-1](evidence/auditoria-final-2026-12-07/aislado-carrera-32-despues-1.json), [2](evidence/auditoria-final-2026-12-07/aislado-carrera-32-despues-2.json), [3](evidence/auditoria-final-2026-12-07/aislado-carrera-32-despues-3.json) |
| 3 | Idempotencia HTTP | En vivo y aislado | PASS | 12 solicitudes simultáneas con la misma clave: 12×201 con el mismo id; SQL: 1 reserva, 1 agenda, 1 clave. Repetición: mismo id. Otra carga: 409 `IDEMPOTENCY_KEY_REUSED`. Otra cuenta: reserva independiente. Dos cargas distintas simultáneas: 1×201 y 1×409. Tras cancelar, la repetición devuelve la respuesta original sin nueva reserva. Sin clave o con 129 caracteres: 400. Precio esperado incorrecto: 409 `PRICE_CHANGED` | Ídem 2 y [aislado-funcional-corregido.json](evidence/auditoria-final-2026-12-07/aislado-funcional-corregido.json) |
| 4 | Seguridad de las API | En vivo y aislado | PASS | 72 comprobaciones aprobadas en cada entorno (detalle en §4.1) y 3 observaciones informativas sobre límites documentados | Ídem 3 |
| 5a | Outbox, publicación e inbox | En vivo | PASS | Devolución repetida: 1 evento en outbox, publicado, 1 registro de inbox | [live-historial-duplicados-directo.json](evidence/auditoria-final-2026-12-07/live-historial-duplicados-directo.json) |
| 5b | Deduplicación ante entregas repetidas | En vivo y aislado | PASS | El mismo evento reentregado 3 veces: inbox 1. Otro `eventId` para la misma devolución: historial 1 con el evento original. DLQ sin cambios | Ídem 5a |
| 5c | Recuperación del outbox con RabbitMQ detenido | Aislado | PASS | Devolución aceptada con el broker detenido; evento pendiente y sin historial; tras reiniciarlo, publicado y aplicado a los 9246 ms del inicio del broker (1611 ms desde su estado saludable) | [aislado-outbox-recuperacion.json](evidence/auditoria-final-2026-12-07/aislado-outbox-recuperacion.json) |
| 5d | Demora transitoria del almacenamiento del consumidor | Aislado | FAIL | Bloqueo de 5 s en `customer_inbox`: el evento pasó a la DLQ (0→1) y el historial quedó en 0; outbox publicado | [aislado-consumidor-bloqueo-dlq.json](evidence/auditoria-final-2026-12-07/aislado-consumidor-bloqueo-dlq.json) |
| 6 | Una sola entrada de historial por devolución | En vivo y aislado | PASS | Historial 1 tras devolución repetida, reentregas y evento alternativo | Ídem 5a y 5b |
| 7 | Frescura de Solr bajo carga | Aislado | PASS | 2 corridas, 16 vehículos en paralelo y 32 lectores: 96 transiciones visibles en < 5 s; máximo 1324,7 ms; 8997 lecturas de fondo sin errores | [corrida 1](evidence/auditoria-final-2026-12-07/aislado-frescura-carga-1.json), [corrida 2](evidence/auditoria-final-2026-12-07/aislado-frescura-carga-2.json) |
| 7b | Frescura con 64 lectores y 16 escritores | Aislado | Inválida | 6 bajas no se escribieron: el gateway rechazó el propio `PUT` con 503 al superar 64 solicitudes en vuelo. No mide frescura; se repitió como 7 | [aislado-funcional-corregido.json](evidence/auditoria-final-2026-12-07/aislado-funcional-corregido.json) |
| 8 | Origen de los 503 durante la caída de Redis | Aislado | PASS (diagnóstico) | Ficha, Redis detenido, 64 trabajadores: 3 respuestas `503 SOURCE_BUSY` de `fleet-a` sobre 31.851. Con Redis activo: 0 sobre 130.242. Redis detenido y reiniciado durante carga de 32/64: 0 sobre 147.172 | [activo](evidence/auditoria-final-2026-12-07/aislado-ficha-redis-activo.json), [detenido](evidence/auditoria-final-2026-12-07/aislado-ficha-redis-detenido.json), [ventana 32](evidence/auditoria-final-2026-12-07/aislado-redis-ventana-32.json), [ventana 64](evidence/auditoria-final-2026-12-07/aislado-redis-ventana-64.json) |
| 9 | Origen de los 503 con 128 trabajadores; bulkhead | En vivo (lectura de configuración) y aislado | PASS (diagnóstico) | Valor efectivo en el gateway en vivo: `GATEWAY_MAX_IN_FLIGHT=64`. Aislado con 64: 22.143 respuestas 503 «Capacidad de entrada temporalmente agotada», instancia `gateway`. Con 256: 25 respuestas 503 `DEPENDENCY_UNAVAILABLE` de Alquileres sobre 22.623 | [límite 64](evidence/auditoria-final-2026-12-07/aislado-bulkhead-limite64.json), [límite 256](evidence/auditoria-final-2026-12-07/aislado-bulkhead-limite256.json) |
| 10 | Caché fría, caliente y deshabilitada | Aislado | PASS | Ver §5.3 | [comparación](evidence/auditoria-final-2026-12-07/aislado-cache-fria-caliente-deshabilitada.json) |
| 11a | Backend: `go test -race -count=1 ./...` con dependencias reales | Aislado | PASS | 251 pruebas/subpruebas aprobadas, 0 fallidas, 1 omitida; `go vet ./...` y `go mod verify` sin hallazgos | [backend-go-test-race.json](evidence/auditoria-final-2026-12-07/backend-go-test-race.json) |
| 11b | Contrato contra el código original del Hospital | — | SKIP | Descarga el repositorio de otro grupo; excluido por la restricción de no contactar sistemas externos | — |
| 11c | Frontend: `vitest run`, `tsc --noEmit`, `vite build` | Local | PASS | 81 aprobadas y 2 omitidas por defecto (recorridos "live"); tipos y build correctos (build en `tmp/audit-final/frontend-dist`) | — |
| 11d | Frontend: recorridos "live" contra servicios reales | Aislado | PASS tras corrección | Cliente PASS; operador FAIL por aserción desactualizada; tras alinearla, 2/2 PASS | [aislado-frontend-live.txt](evidence/auditoria-final-2026-12-07/aislado-frontend-live.txt) |
| 11e | `cmd/checkshared` | En vivo | PASS | Autenticación, lista mínima, paginación y aislamiento administrativo | [live-checkshared.txt](evidence/auditoria-final-2026-12-07/live-checkshared.txt) |
| 11f | `scripts/check-api-docs.py` y configuración de despliegue | Local | PASS | 53 operaciones y 288 ejemplos; `check-deploy-config.py` PASS; `bash -n scripts/deploy-vm.sh` correcto | — |
| 12 | Revisión de funcionalidad incompleta, errores silenciosos y seguridad | — | Completada | Ver §6 | — |
| 13 | Revisión de ADR, documentación, POSTMORTEM y evidencias | — | Completada | Ver §9 | — |
| 14 | Comparación con el enunciado | — | Completada | Ver §11 | — |

### Pruebas informadas por el equipo y no reejecutadas

Las siguientes pruebas figuran como realizadas en la solicitud de auditoría. Esta auditoría no las repitió completas y no les asigna un estado propio: caída y recuperación de Solr, de una y ambas réplicas de Fleet, PostgreSQL, MongoDB, Indexer y RabbitMQ (para Flota); balanceo y reincorporación; consistencia eventual de dos vehículos durante la caída de RabbitMQ; Circuit Breaker de Redis y alertas; backoff del Indexer; logs, correlación y Jaeger; Grafana y siete targets de Prometheus; conflictos manuales; roles desde el frontend; retiro, devolución y cancelación; cargas de 1 a 128 trabajadores; Redis activo, caído y recuperado; seis tests de integración PostgreSQL; dieciséis tests unitarios de Rentals; concurrencia (16) e idempotencia (12) a nivel PostgreSQL. Varias quedan reforzadas indirectamente: las réplicas de Fleet se observaron en el smoke, la recuperación de RabbitMQ en 5c y la suite completa en 11a.

## 3. Comandos ejecutados

Las credenciales se tomaron del `.env` del entorno correspondiente y nunca se imprimieron. `<amqp>` es el puerto publicado por `docker port <proyecto>-rabbitmq-1 5672`.

```text
# En vivo (cc-own-rentals)
go run ./cmd/smoke -history -env=          # SMOKE_GATEWAY_URL=http://127.0.0.1:64591; SMOKE_{CUSTOMERS,RENTALS}_DATABASE_URL en 127.0.0.1:59100
go build -o tmp/audit-final/auditcheck.exe ./cmd/auditcheck
tmp/audit-final/auditcheck.exe -gateway http://127.0.0.1:64591 -postgres 127.0.0.1:59100 -rabbitmq 127.0.0.1:<amqp> \
  -scenarios security,concurrency,idempotency,history,duplicates -rounds 5
go run ./cmd/checkshared -url http://127.0.0.1:64591
docker inspect cc-own-rentals-gateway-1        # sólo GATEWAY_MAX_IN_FLIGHT y URLs internas

# Aislado (cc-final-audit-20261207)
git archive HEAD | tar -x -C tmp/final-audit-20261207 && go run ./cmd/devsetup
go run ./cmd/localup -project cc-final-audit-20261207 -override compose.isolated.yaml -wait-timeout 600
auditcheck ... -project cc-final-audit-20261207 -scenarios outbox-recovery,consumer-stall
auditcheck ... -scenarios concurrency -rounds 10 -requests 32            # antes y después de la corrección
auditcheck ... -scenarios freshness -fresh-vehicles 16 -fresh-readers 32
auditcheck ... -scenarios load -load-path "/v1/availability?..." -load-levels 32,64,128 -load-duration 15s
GATEWAY_MAX_IN_FLIGHT=256 docker compose -p cc-final-audit-20261207 ... up -d --no-deps --wait gateway   # luego restaurado a 64
auditcheck ... -scenarios load -load-path /v1/vehicles/auto-001 -load-levels 1,8,16,32,64   # Redis activo y detenido
docker compose -p cc-final-audit-20261207 ... -f cache-disabled.override.yaml up -d --no-deps fleet-a fleet-b   # REDIS_ADDR vacío; luego restaurado
go test -race -count=1 -timeout 600s -json ./...   # TEST_* hacia el aislado y Redis de presión dedicado
go vet ./... ; go mod verify
npx vitest run ; npx tsc --noEmit ; npx vite build --outDir ../tmp/audit-final/frontend-dist
npx vitest run src/live.test.tsx src/operator/operator.live.test.tsx   # cuentas de prueba creadas en el aislado
tmp/api-check313/Scripts/python.exe -I scripts/check-api-docs.py
docker compose -f compose.yaml -f compose.deploy.yaml config --format json | python scripts/check-deploy-config.py
```

Toda detención de dependencias se realizó en el proyecto aislado, con restauración en bloques `finally`. Redis, RabbitMQ, `fleet-a`, `fleet-b` y el gateway aislados terminaron saludables y con su configuración original (`REDIS_ADDR=redis:6379`, `GATEWAY_MAX_IN_FLIGHT=64`).

## 4. Resultados por área

### 4.1 Seguridad

Comprobaciones aprobadas en vivo (ejecución `42087b77f842`) y en el aislado:

- **Sin credencial:** 401 en vehículos, reservas propias y operativas, cuentas, clientes, personal y `/v1/session`.
- **Credenciales inválidas:** bearer inexistente, esquema Basic, cookie no JWT: 401. Un JWT válido enviado como bearer también recibe 401: el bearer admite sólo credenciales de aplicación.
- **JWT manipulados:** control positivo con un JWT firmado con la clave local: 200. Vencido (hace 5 min y hace 1 s), emisor o audiencia incorrectos, rol `gym` o `service`, sujeto no UUID, `iat` futuro, otra clave Ed25519, `alg=none` y rol alterado a `admin` conservando la firma: 401.
- **Encabezados de identidad falsificados** (`X-Role`, `X-User-Id`, `X-Customer-Id`, `X-Forwarded-User`) con sesión de cliente sobre rutas administrativas: 403.
- **Permisos por rol:** cliente sin cuentas, autoasignación de rol, alta de vehículos, personal, listado o alta de clientes, mantenimiento ni reservas ajenas (403; ficha de cliente ajeno 404). Empleado sin cuentas, cambio de rol, alta de vehículos ni personal (403); con listado de clientes y reservas por cliente (200). Administrador con JWT: cuentas y personal 200. Credencial del gimnasio: 403 en reservas y cuentas. Credencial de aplicación cliente en rutas personales: 401. Registro con campo `role`: 400.
- **Ownership:** la reserva creada por A toma su identidad del JWT. B recibe 404 al consultarla o cancelarla por ruta propia u operativa, 403 al reservar a nombre de A o listar sus reservas, y su listado no la incluye. El administrador por ruta personal: 404; el empleado por ruta operativa: 200. A no puede retirar su propia reserva (403) ni agregar `status` (400). La reserva permanece `RESERVED`.
- **Origen cruzado:** `POST` y `DELETE` con cookie y `Origin`/`Sec-Fetch-Site: cross-site`: 403.
- **Refresh:** rotación con credenciales nuevas; reutilización del refresh anterior 401; logout 204; refresh posterior 401.
- **Último administrador:** en el aislado, el sistema rechazó con 409 degradar a la única cuenta administradora (regla de negocio verificada).

Observaciones informativas, coherentes con los límites documentados en [SEGURIDAD-AUTENTICACION](SEGURIDAD-AUTENTICACION.md): el access JWT sigue aceptándose después del logout y después de degradar el rol hasta su vencimiento (TTL configurado: 15 min). El JWT nuevo de la cuenta degradada recibe 403.

### 4.2 Concurrencia, idempotencia y mensajería

Ver tabla, filas 2, 3, 5 y 6. En vivo, con 16 solicitudes por ronda, no apareció el defecto; requiere más competidores (§6.1). La serialización por vehículo no altera la autoridad de la restricción de exclusión ni afecta a otros vehículos.

## 5. Métricas reales

### 5.1 Bulkhead del gateway (aislado, `/v1/availability`, rol client, 15 s por etapa)

| Límite | Trabajadores | Solicitudes | Éxitos/s | p50 | p95 | p99 | Respuestas no 200 |
| --- | --- | --- | --- | --- | --- | --- | --- |
| 64 | 32 | 18.211 | 1213,1 | 22,2 ms | 53,7 ms | 86,1 ms | 0 |
| 64 | 64 | 20.368 | 1354,3 | 43,4 ms | 85,2 ms | 109,8 ms | 0 |
| 64 | 128 | 38.674 | 1098,4 | 35,9 ms | 129,2 ms | 196,6 ms | 22.143 × 503 del gateway (bulkhead) |
| 256 | 64 | 19.954 | 1323,8 | 41,7 ms | 97,1 ms | 139,4 ms | 0 |
| 256 | 128 | 22.623 | 1502,3 | 76,6 ms | 159,0 ms | 208,3 ms | 25 × 503 `DEPENDENCY_UNAVAILABLE` (Alquileres) |

Los percentiles incluyen todas las respuestas; los rechazos rápidos reducen la mediana con límite 64.

### 5.2 Ficha de vehículo con Redis activo y detenido (aislado, 15 s por etapa)

| Trabajadores | Redis activo: sol./s, p95 | Redis detenido: sol./s, p95 | 503 con Redis detenido |
| --- | --- | --- | --- |
| 1 | 316,0; 6,89 ms | 202,0; 8,99 ms | 0 |
| 8 | 1604,7; 9,01 ms | 1472,4; 9,66 ms | 0 |
| 16 | 1901,4; 16,62 ms | 1935,7; 15,95 ms | 0 |
| 32 | 2085,2; 30,29 ms | 2245,6; 25,81 ms | 0 |
| 64 | 2767,7; 44,02 ms | 2121,2; 55,55 ms | 3 × `SOURCE_BUSY` (`fleet-a`) |

### 5.3 Caché fría, caliente y deshabilitada (aislado)

Ruta `GET /v1/vehicles/{id}` por gateway, rol client, 200 vehículos propios recorridos en turno, concurrencia 8, 20 s por fase sostenida. "Fría" parte de Redis vaciado con `FLUSHALL`; "deshabilitada" recrea `fleet-a` y `fleet-b` con `REDIS_ADDR` vacío. Lecturas de Flota: `fleet_source_reads_total{operation="detail"}` sumado en ambas réplicas. MongoDB: delta de `opcounters.query`, que incluye actividad de fondo (≈ 5 consultas/s).

| Fase | Solicitudes | Sol./s | p50 | p95 | p99 | Hits / misses | Lecturas de Flota a MongoDB | Consultas MongoDB |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Primera pasada fría | 200 | 1301,7 | 5,32 ms | 9,94 ms | 15,47 ms | 0 / 200 | 200 | 220 |
| Primera pasada caliente | 200 | 1036,3 | 6,87 ms | 14,55 ms | 20,81 ms | 200 / 0 | 0 | 20 |
| Primera pasada deshabilitada | 200 | 1766,3 | 4,08 ms | 6,44 ms | 12,24 ms | — | 200 | 219 |
| Caliente sostenida | 32.150 | 1607,4 | 4,36 ms | 8,96 ms | 13,78 ms | 32.150 / 0 | 0 | 99 |
| Fría sostenida | 30.396 | 1519,6 | 4,49 ms | 9,85 ms | 15,24 ms | 30.196 / 200 | 200 | 301 |
| Deshabilitada sostenida | 29.880 | 1493,9 | 4,76 ms | 9,43 ms | 14,56 ms | — | 29.880 | 29.980 |

Con la caché caliente, las lecturas de fichas a MongoDB pasan de ~1494/s a 0, y el rendimiento sube 7,6 %, con p95 similar. Las primeras pasadas de 200 solicitudes son demasiado breves para conclusiones de latencia. El impacto observable de la caché en este laboratorio es la descarga de MongoDB, no la latencia.

### 5.4 Frescura de búsqueda bajo carga

Ver fila 7: alta p50 1244–1269 ms, modificación p50 1239–1256 ms, baja p50 1160–1241 ms; máximo 1324,7 ms. Los tiempos se miden desde antes de cada escritura HTTP.

## 6. Problemas detectados y causas

### 6.1 Cascada de deadlocks en la agenda — corregido

- **Síntoma:** 503 para todas las solicitudes de una ronda concurrente de 32, sin ganador; el reintento con la misma clave resolvía correctamente.
- **Diagnóstico:** traza Jaeger: Clientes y Flota respondieron en ~2 ms; el resto ocurrió en la transacción. Duraciones en escalera de 1 s (1008, 2007, 3009, 4003 ms). PostgreSQL registró `deadlock detected` cada segundo y `canceling statement due to user request` al cumplirse los 5 s del handler. `deadlock_timeout=1s`.
- **Causa raíz:** varias inserciones especulativas en `rental_agenda` esperan mutuamente al verificar la restricción de exclusión GiST. PostgreSQL elimina un participante por ciclo y por `deadlock_timeout`; con decenas de competidores la cola supera el presupuesto.
- **Riesgo previo:** sin pérdida ni duplicación (la restricción seguía siendo autoritativa), pero con conflictos informados como indisponibilidad y reservas legítimas rechazadas transitoriamente en picos de demanda.

### 6.2 Evento de historial apartado en la DLQ ante una demora breve — abierto

- **Reproducción:** bloqueo `ACCESS EXCLUSIVE` de 5 s sobre `customer_inbox` en el aislado mientras se devuelve una reserva. El consumidor registró `history_message_failed reason=storage_failure`; DLQ 0→1; historial 0 después de 25 s.
- **Causa:** `services/customers/data/consumer.go` realiza tres intentos con 1 s de plazo y esperas de 100/200/300 ms (≈ 3,6 s en total) y luego hace `Nack` sin reencolar. No existe alerta sobre `customers.rental-history.failed` en `infra/prometheus/alerts.yml` ni herramienta de reproceso.
- **Consecuencia:** pérdida silenciosa del historial hasta una intervención manual; el outbox ya figura publicado y no vuelve a emitir.
- **Opciones para decidir:** (a) reencolar con espera las fallas de almacenamiento y reservar la DLQ para contratos inválidos; (b) conservar la política y agregar alerta y comando de reproceso de la DLQ; (c) ampliar los intentos. Cualquiera modifica lo establecido en ADR-016 o agrega alcance; requiere autorización.

### 6.3 Prueba "live" del operador desactualizada — corregida

`frontend/src/operator/operator.live.test.tsx` esperaba el texto exacto "Vehículo registrado."; `c3b50af` cambió el mensaje en `Vehicles.tsx`. Al omitirse por defecto, la CI no lo detectaba.

### 6.4 Bulkhead de lectura de Flota con Redis caído — diseño, sin cambios

Con Redis detenido, cada lectura va a MongoDB con un máximo de 32 concurrentes por réplica. El gateway admite 64 y NGINX reparte en round-robin, sin `least_conn`; una réplica puede superar momentáneamente 32 y responder `503 SOURCE_BUSY`. Frecuencia observada: 3 de 31.851 a 64 trabajadores. NGINX no reintenta 503 (`proxy_next_upstream error timeout`). Mitigaciones posibles, no aplicadas para no alterar D12/D13 sin decisión: `least_conn`, cupo mayor al límite del gateway dividido por réplicas o reintento único de lectura.

### 6.5 Sobrecarga con 128 trabajadores — diseño, sin cambios

El límite efectivo del gateway en vivo es 64 (`compose.yaml` usa `${GATEWAY_MAX_IN_FLIGHT:-64}`; el `.env` lo deja vacío). Los 503 observados son el rechazo de admisión documentado en ADR-013. Con 256, el rendimiento útil a 128 trabajadores subió de 1098 a 1502 sol./s y la presión pasó a Alquileres (25 errores de dependencia).

### 6.6 Otras observaciones

- **Herramientas con puertos o proyecto fijos:** `cmd/messagecheck` usa `127.0.0.1:55672`; `cmd/smoke` usa por defecto PostgreSQL `55432`; `scripts/verify-resilience.ps1` y `scripts/measure-cache.ps1` fijan el proyecto `car-cruds` y requieren PowerShell 7. No funcionan directamente sobre `cc-own-rentals`; se documenta en lugar de modificarlas.
- **Imágenes en vivo sin etiqueta de revisión:** `gateway` y `employees` de `cc-own-rentals` se construyeron el 6 de diciembre sin `org.opencontainers.image.revision`. Las comprobaciones funcionales aprobaron (incluida `/v1/admin/accounts`), pero no puede acreditarse por etiqueta que correspondan a `c3b50af`.
- **Credenciales de aplicación:** `AUTH_ADMIN_TOKEN` y `AUTH_SERVICE_TOKEN` son bearer estáticos sin vencimiento con privilegios completos; su protección depende del `.env`. Es un límite documentado, no una falla verificada.
- **Límite de intentos de login por instancia** de Clientes: documentado; requiere almacenamiento compartido si se agregan réplicas.
- **RabbitMQ publica un puerto efímero** que cambia al reiniciar el contenedor; las herramientas deben consultarlo con `docker port`.

## 7. Correcciones efectuadas y archivos modificados

| Archivo | Cambio |
| --- | --- |
| `services/rentals/adapters/postgres/repository.go` | `lockVehicleAgenda`: `pg_advisory_xact_lock(hashtextextended('rental-agenda\n'+vehicleId,0))` antes de insertar en la agenda, tanto en reservas como en mantenimiento (que ahora usa una transacción explícita). Mismos códigos de error |
| `services/rentals/adapters/postgres/repository_integration_test.go` | `TestRealPostgresManyConcurrentReservationsResolveAsConflicts`: 20 rondas de 32 reservas simultáneas con plazo de 5 s cada una; exige 1 ganador, 31 conflictos y ninguna indisponibilidad. Antes de la corrección falló 3 de 3 veces (p. ej. ronda 9: 1 ganador y 31 indisponibles a los 5,0 s); después aprobó 3 de 3 |
| `frontend/src/operator/operator.live.test.tsx` | Aserción alineada con el mensaje vigente y con el test unitario: `/Vehículo registrado.*puede demorar/` |
| `cmd/auditcheck/*` (nuevo) | Herramienta de verificación por gateway utilizada en esta auditoría, con README |
| `docs/AUDITORIA-FINAL.md` (nuevo), `docs/evidence/auditoria-final-2026-12-07/` (nuevo) | Informe y evidencias sin secretos (comprobación automática contra los 30 valores sensibles de ambos `.env`: 0 coincidencias) |
| `docs/adr/ADR-006`, `ADR-007`, `ADR-010`, `ADR-012`, `ADR-013`, `ADR-016`, `ADR-022`, `docs/POSTMORTEM.md`, `docs/ESTADO-IMPLEMENTACION.md` | Una nota fechada al inicio de cada documento con resultados verificados; se conserva el texto anterior |

La corrección de Alquileres se desplegó sólo en el proyecto aislado. El stack `cc-own-rentals` sigue con la imagen de `c3b50af`; su actualización queda a decisión del equipo.

## 8. Regresión posterior a las correcciones

| Verificación | Resultado |
| --- | --- |
| Suite de Alquileres con `-race` y PostgreSQL real | PASS, incluida la prueba nueva |
| Suite completa `go test -race ./...` con dependencias reales, `go vet`, `go mod verify` | 251 PASS, 0 FAIL, 1 SKIP (contrato hospitalario externo) |
| Concurrencia HTTP 10 × 32, tres corridas | 0 respuestas 503 en 960 |
| Seguridad, idempotencia, historial y duplicados en el aislado corregido | 91 PASS (la única falla de esa ejecución es la frescura inválida 7b) |
| Smoke `-history` en el aislado corregido | PASS, 79 solicitudes |
| Frontend unitario y recorridos "live" | 81 PASS + 2/2 "live" PASS; `tsc` y build correctos |

## 9. Estado de ADR y documentación

| Decisión | Registro vigente | Revisión de esta auditoría |
| --- | --- | --- |
| D1 límites | ADR-018 (sobre ADR-014) | Sin cambios; los cuatro servicios y el gateway operan |
| D2 arquitectura interna | ADR-002 | Sin cambios; la corrección se limita al adaptador PostgreSQL de Alquileres (hexagonal) |
| D3 persistencia | ADR-018 (sobre ADR-015) | Sin cambios |
| D4 consistencia | ADR-004 | **Sin modificar por esta auditoría:** contiene una nota local del equipo sin commit (07/12/2026) que atribuye a los deadlocks un 503 transitorio y declara que no se cambió la implementación. Debe actualizarla el equipo con §6.1 si acepta la corrección |
| D5 comunicación | ADR-016 | Nota agregada: deduplicación verificada y brecha de la DLQ sin reproceso ni alerta |
| D6 búsqueda | ADR-006 | Nota agregada: frescura bajo carga < 5 s, máximo 1,32 s |
| D7 caché | ADR-007 | Nota agregada: comparación fría/caliente/deshabilitada equivalente |
| D8 contrato propio | ADR-017/018 | `checkshared` en vivo PASS; aceptación externa pendiente |
| D9 consumo | ADR-019 | No verificado (externo excluido) |
| D10 resiliencia | ADR-010 | Nota agregada: recuperación de outbox, demora del consumidor y `SOURCE_BUSY` |
| D11 observabilidad | ADR-011 | Sin cambios; trazas Jaeger y logs estructurados utilizados para el diagnóstico |
| D12 balanceo | ADR-012 | Nota agregada: round-robin frente al bulkhead de lectura |
| D13 capacidad | ADR-013 | Nota agregada: origen de los 503 y comparación de límite 64/256 |

También se agregaron notas a ADR-022 (verificación de JWT), al [POSTMORTEM](POSTMORTEM.md) y a [ESTADO-IMPLEMENTACION](ESTADO-IMPLEMENTACION.md). ARCHITECTURE no se modificó: la deuda de §6.2 debe incorporarse a sus limitaciones conocidas si el equipo decide aceptarla. Los documentos sin commit preexistentes (`CONCURRENCIA-CONSISTENCIA-IDEMPOTENCIA.md`, `DEMO-EXAMEN-CONSISTENCIA.md`, `SQL-DEMO-CONSISTENCIA.sql`, evidencias del 7 de diciembre y `scripts/check-consistency.py`) no se modificaron. Su afirmación de que el deadlock produce un 503 transitorio sin cambios de implementación queda superada por §6.1 a partir de la corrección.

## 10. Estado final de los contenedores

- **`cc-own-rentals`:** 17 servicios en ejecución y saludables (`rabbit-init` finalizado con 0); los mismos contenedores que al inicio, sin recreaciones ni cambios de configuración por esta auditoría. Puertos: gateway 64591, web 64592, PostgreSQL 59100, Grafana 3000, Prometheus 9090, Jaeger 64590, RabbitMQ 60895.
- **`cc-final-audit-20261207`:** proyecto aislado de esta auditoría con la corrección de Alquileres; servicios restaurados a su configuración original. Se detiene al finalizar sin eliminar volúmenes; puede eliminarse por completo con `docker compose -p cc-final-audit-20261207 down -v` desde `tmp/final-audit-20261207`, ya que no contiene datos del proyecto.
- **`cc-startup-audit-20261207`:** proyecto aislado preexistente; no se utilizó ni modificó.

## 11. Comparación con el enunciado

El enunciado está disponible localmente en `Enunciado TP Final.md`. Estado según la evidencia de esta auditoría; "no verificado aquí" no implica incumplimiento.

| Requisito | Estado |
| --- | --- |
| 2.1 Tres microservicios, gateway y dos patrones | Cumplido: Clientes, Flota, Alquileres, Empleados y gateway operativos; capas y hexagonal (ADR-002) |
| 2.2 Frontend para todas las funcionalidades | Recorridos de cliente y operador verificados con servicios reales; la cobertura total de funcionalidades no se auditó aquí |
| 2.3 Balanceo con dos instancias y observación | Dos réplicas observadas por `X-Service-Instance` en el smoke |
| 2.5 Síncrona y asíncrona | Plazos y errores verificados; eventos, idempotencia y DLQ verificados; brecha de reproceso (§6.2) |
| 2.6 Búsqueda y retraso tolerable | Frescura < 5 s bajo carga verificada |
| 2.7 Caché con métricas | Comparación equivalente completada (§5.3) |
| 2.8 Consistencia, relacional y no relacional | PostgreSQL y MongoDB; reservas sin duplicación ni pérdida; deadlocks corregidos |
| 2.9 Resiliencia y POSTMORTEM | Protecciones verificadas; POSTMORTEM actualizado |
| 2.10 Observabilidad | Logs, trazas y métricas utilizados en el diagnóstico; tablero informado por el equipo |
| 2.11 Testing unitario, integración y carga | 251 + 81 pruebas, integración real por servicio y cargas documentadas |
| 2.12 Puesta en marcha y secretos | `cmd/localup` levantó un entorno limpio; secretos fuera de Git |
| 4 Integración entre grupos | Pendiente de coordinación (§13) |
| Despliegue en la nube con URL pública | No verificado aquí |

## 12. Evaluación de preparación para la entrega

- **Listo con evidencia local:** dominio de alquileres de punta a punta, seguridad de sesiones y roles, concurrencia e idempotencia, mensajería con deduplicación, búsqueda, caché, resiliencia ante caídas, pruebas automatizadas y arranque local.
- **Antes de integrar en `main`:** revisar mediante pull request la corrección de la agenda (cambio de comportamiento de concurrencia) y decidir si se redespliega Alquileres en `cc-own-rentals` para la demostración.
- **Riesgo a resolver o declarar:** pérdida silenciosa del historial ante una demora de almacenamiento (§6.2). Si no se corrige, debe figurar como deuda técnica aceptada en `docs/ARCHITECTURE.md`.
- **Fuera del alcance de esta auditoría:** despliegue público, integración real con Hospital y Gimnasio y aceptación de la cátedra.

## 13. Pendientes de integraciones externas

### Hospital (consumo de Turnos para socios)

- No se contactó el servicio real ni se descargó el código del proveedor; `TestCarCrudsConsumesUnmodifiedHospitalAppointments` quedó omitida (SKIP).
- Pendientes registrados en [INTEGRACIONES](INTEGRACIONES.md): aceptación formal del hospital (EXT-07); alta, identidad y habilitación de empleados como pacientes (EXT-08); pertenencia de turnos previos al contrato de socios (EXT-09); ensayo conjunto y jornada de fallas controladas del proveedor.

### Gimnasio (consumo de la lista de empleados propia)

- No se contactó el sistema del gimnasio. `checkshared` verificó la capacidad propia en el entorno local.
- Pendientes registrados: aceptación del contrato 0.4.0 y del mecanismo de devolución de membresías, uso y costos (EXT-03, EXT-04); semántica de uso y costos (EXT-05, EXT-06); población e identificadores compartidos (EXT-01, EXT-02); ensayo conjunto con el productor del gimnasio.

## 14. Estado de Git

- Rama `feature/auth-security-improvements`: commit local `cf33f02` sobre `c3b50af`, un commit por delante de `origin/feature/auth-security-improvements`. **Sin push**; `main` no se modificó.
- Quedan sin commit, intactos, los cambios previos del equipo: `docs/adr/ADR-004-consistencia-concurrencia.md` (modificado), `docs/CONCURRENCIA-CONSISTENCIA-IDEMPOTENCIA.md`, `docs/DEMO-EXAMEN-CONSISTENCIA.md`, `docs/SQL-DEMO-CONSISTENCIA.sql`, cuatro evidencias `docs/evidence/*-2026-12-07.*` y `scripts/check-consistency.py`.
- Este informe se agregó en un commit posterior de la misma rama.
