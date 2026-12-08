# Auditoría técnica final

| Campo | Valor |
| --- | --- |
| Fecha | 7 de diciembre de 2026 |
| Rama | `feature/auth-security-improvements` |
| Revisión base | `c3b50af` (fix: correct rental routes, outage sessions and vehicle feedback); correcciones autorizadas en `bc32321` y `7cc7d6a` (§15) |
| Entorno principal | Proyecto Docker `cc-own-rentals`: gateway `127.0.0.1:64591`, frontend `127.0.0.1:64592`, PostgreSQL `127.0.0.1:59100`, Grafana `3000`, Prometheus `9090`, Jaeger `64590` |
| Entorno aislado | Proyecto Docker `cc-final-audit-20261207`, construido con `git archive HEAD` en `tmp/final-audit-20261207`, `.env` propio generado por `cmd/devsetup` y puertos efímeros de loopback |
| Plataforma | Windows 11, Docker Desktop, Go 1.26.1, Node/Vitest 5.1.0; generador de carga y servicios en el mismo equipo |
| Evidencia | [evidence/auditoria-final-2026-12-07](evidence/auditoria-final-2026-12-07/) |

## 1. Resumen ejecutivo

Se ejecutaron las catorce verificaciones pendientes. El smoke integral con historial, la seguridad de las API, la concurrencia y la idempotencia por HTTP, el outbox/inbox con entregas repetidas, el historial único por devolución, la frescura de Solr bajo carga, la comparación de caché y las suites de regresión aprobaron con evidencia real.

La auditoría encontró dos defectos reales y una prueba desactualizada:

1. **Corregido — cascada de deadlocks en reservas concurrentes.** Con 32 solicitudes simultáneas sobre el mismo vehículo y período, PostgreSQL formaba ciclos de deadlock entre inserciones verificadas por la restricción GiST `rental_no_overlap` y los resolvía de a uno por `deadlock_timeout` (1 s). En una de cada diez rondas la cola superaba el plazo de 5 s: las 32 solicitudes, incluida la ganadora, recibían 503. No hubo doble reserva, pero un conflicto de negocio se informaba como indisponibilidad. Se serializaron por vehículo las inserciones en la agenda con un advisory lock transaccional. Después de la corrección: 0 respuestas 503 en 960 solicitudes.
2. **Corregido tras autorización (§15) — pérdida silenciosa de historial ante una demora de almacenamiento.** Si el almacenamiento de Clientes quedaba bloqueado unos 5 s mientras llegaba `RentalCompleted.v1`, el consumidor agotaba tres intentos de 1 s y enviaba el mensaje a la DLQ. El outbox figuraba publicado y el historial no se escribía; el reproceso y la alerta previstos no existían. Con la autorización del equipo, Clientes reintenta ahora con esperas diferidas, conserva en la cola de fallidos los eventos con su motivo, alerta en Prometheus/Grafana y dispone de un comando de reproceso.
3. **Corregido — prueba "live" del panel del operador desactualizada.** `c3b50af` amplió el mensaje "Vehículo registrado." y actualizó el test unitario, pero no la prueba opcional contra servicios reales, que se omite por defecto.

Los 503 bajo sobrecarga provienen del bulkhead del gateway con `GATEWAY_MAX_IN_FLIGHT=64`. Los 503 durante la caída de Redis provienen del bulkhead de lecturas a MongoDB de Flota (32 por réplica) con reparto round-robin. Ambos son rechazos explícitos de diseño, no fallas.

Después de validar ambas correcciones en el entorno aislado, se redesplegaron sólo Alquileres y Clientes en `cc-own-rentals` (`7cc7d6a`). Los otros 16 contenedores, los puertos, las credenciales, los volúmenes y los datos se conservaron, y las pruebas funcionales y de regresión repetidas en vivo aprobaron (§15). Las integraciones reales con Hospital y Gimnasio no se contactaron.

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
| 5d | Demora transitoria del almacenamiento del consumidor, revisión `c3b50af` | Aislado | FAIL | Bloqueo de 5 s en `customer_inbox`: el evento pasó a la DLQ (0→1) y el historial quedó en 0; outbox publicado | [aislado-consumidor-bloqueo-dlq.json](evidence/auditoria-final-2026-12-07/aislado-consumidor-bloqueo-dlq.json) |
| 5e | Demora y caídas de la base de Clientes, inválidos, agotamiento, reproceso y alertas, con corrección | Aislado | PASS | 39 comprobaciones; detalle en §15.2 | [§15.2](#152-pruebas-en-el-entorno-aislado) |
| 15 | Redespliegue y regresión en vivo | En vivo | PASS | Datos previos conservados; 104 + 23 comprobaciones, smoke y `checkshared`; detalle en §15.4 | [§15.4](#154-redespliegue-en-cc-own-rentals) |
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
go run ./cmd/checkshared -url http://127.0.0.1:64591 -env .env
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

### 6.2 Evento de historial apartado en la DLQ ante una demora breve — corregido (§15)

- **Reproducción:** bloqueo `ACCESS EXCLUSIVE` de 5 s sobre `customer_inbox` en el aislado mientras se devuelve una reserva. El consumidor registró `history_message_failed reason=storage_failure`; DLQ 0→1; historial 0 después de 25 s.
- **Causa:** `services/customers/data/consumer.go` realiza tres intentos con 1 s de plazo y esperas de 100/200/300 ms (≈ 3,6 s en total) y luego hace `Nack` sin reencolar. No existe alerta sobre `customers.rental-history.failed` en `infra/prometheus/alerts.yml` ni herramienta de reproceso.
- **Consecuencia:** pérdida silenciosa del historial hasta una intervención manual; el outbox ya figura publicado y no vuelve a emitir.
- **Opciones planteadas:** (a) reencolar con espera las fallas de almacenamiento y reservar la DLQ para contratos inválidos; (b) conservar la política y agregar alerta y comando de reproceso de la DLQ; (c) ampliar los intentos.
- **Resolución:** el equipo autorizó combinar (a) y (b); se implementó según la revisión de ADR-016 del 7 de diciembre (§15.1).

### 6.3 Prueba "live" del operador desactualizada — corregida

`frontend/src/operator/operator.live.test.tsx` esperaba el texto exacto "Vehículo registrado."; `c3b50af` cambió el mensaje en `Vehicles.tsx`. Al omitirse por defecto, la CI no lo detectaba.

### 6.4 Bulkhead de lectura de Flota con Redis caído — diseño, sin cambios

Con Redis detenido, cada lectura va a MongoDB con un máximo de 32 concurrentes por réplica. El gateway admite 64 y NGINX reparte en round-robin, sin `least_conn`; una réplica puede superar momentáneamente 32 y responder `503 SOURCE_BUSY`. Frecuencia observada: 3 de 31.851 a 64 trabajadores. NGINX no reintenta 503 (`proxy_next_upstream error timeout`). Mitigaciones posibles, no aplicadas para no alterar D12/D13 sin decisión: `least_conn`, cupo mayor al límite del gateway dividido por réplicas o reintento único de lectura.

### 6.5 Sobrecarga con 128 trabajadores — diseño, sin cambios

El límite efectivo del gateway en vivo es 64 (`compose.yaml` usa `${GATEWAY_MAX_IN_FLIGHT:-64}`; el `.env` lo deja vacío). Los 503 observados son el rechazo de admisión documentado en ADR-013. Con 256, el rendimiento útil a 128 trabajadores subió de 1098 a 1502 sol./s y la presión pasó a Alquileres (25 errores de dependencia).

### 6.6 Otras observaciones

- **Herramientas con puertos o proyecto fijos — corregido (§15.3):** `cmd/messagecheck` usaba `127.0.0.1:55672`; `cmd/smoke` usaba por defecto PostgreSQL `55432`; `scripts/verify-resilience.ps1` y `scripts/measure-cache.ps1` fijaban el proyecto `car-cruds` y requieren PowerShell 7. No funcionaban directamente sobre `cc-own-rentals`.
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

Las correcciones autorizadas posteriores (historial, herramientas, documentación) se detallan en §15.1 y §15.3. Alquileres y Clientes se redesplegaron en `cc-own-rentals` con `7cc7d6a` (§15.4).

## 8. Regresión posterior a las correcciones

| Verificación | Resultado |
| --- | --- |
| Suite de Alquileres con `-race` y PostgreSQL real | PASS, incluida la prueba nueva |
| Suite completa `go test -race ./...` con dependencias reales, `go vet`, `go mod verify` | 251 PASS, 0 FAIL, 1 SKIP (contrato hospitalario externo) |
| Concurrencia HTTP 10 × 32, tres corridas | 0 respuestas 503 en 960 |
| Seguridad, idempotencia, historial y duplicados en el aislado corregido | 91 PASS (la única falla de esa ejecución es la frescura inválida 7b) |
| Smoke `-history` en el aislado corregido | PASS, 79 solicitudes |
| Frontend unitario y recorridos "live" | 81 PASS + 2/2 "live" PASS; `tsc` y build correctos |
| Suite completa tras las correcciones autorizadas (`go test -race ./...`, `TEST_AMQP_URL` incluido) | 262 PASS, 0 FAIL, 1 SKIP; `go vet` sin hallazgos; Vitest 81 PASS y `tsc` correcto |
| Seguridad, concurrencia e idempotencia en el aislado con Clientes nuevo | 93 PASS, 3 INFO; 0 respuestas 503 en el primer intento sobre 96 |
| Mismas pruebas en vivo tras el redespliegue | Ver §15.4 |

## 9. Estado de ADR y documentación

| Decisión | Registro vigente | Revisión de esta auditoría |
| --- | --- | --- |
| D1 límites | ADR-018 (sobre ADR-014) | Sin cambios; los cuatro servicios y el gateway operan |
| D2 arquitectura interna | ADR-002 | Sin cambios; la corrección se limita al adaptador PostgreSQL de Alquileres (hexagonal) |
| D3 persistencia | ADR-018 (sobre ADR-015) | Sin cambios |
| D4 consistencia | ADR-004 | Versión 0.4: nota y sección «Revisión — 7 de diciembre de 2026» con la serialización por vehículo, su alcance, duración, orden de bloqueos y evidencia. La nota local del equipo sin commit se conserva intacta en la copia de trabajo y no se incluyó en el commit |
| D5 comunicación | ADR-016 | Versión 0.4: revisión de reintentos diferidos, cola de fallidos con motivo, alertas y reproceso |
| D6 búsqueda | ADR-006 | Nota agregada: frescura bajo carga < 5 s, máximo 1,32 s |
| D7 caché | ADR-007 | Nota agregada: comparación fría/caliente/deshabilitada equivalente |
| D8 contrato propio | ADR-017/018 | `checkshared` en vivo PASS; aceptación externa pendiente |
| D9 consumo | ADR-019 | No verificado (externo excluido) |
| D10 resiliencia | ADR-010 | Notas: recuperación de outbox, demora del consumidor y `SOURCE_BUSY`; resolución del historial (07/12) |
| D11 observabilidad | ADR-011 | Nota: métricas, alertas y paneles del historial de Clientes |
| D12 balanceo | ADR-012 | Nota agregada: round-robin frente al bulkhead de lectura |
| D13 capacidad | ADR-013 | Nota agregada: origen de los 503 y comparación de límite 64/256 |

También se agregaron notas a ADR-022 (verificación de JWT), al [POSTMORTEM](POSTMORTEM.md) y a [ESTADO-IMPLEMENTACION](ESTADO-IMPLEMENTACION.md). ARCHITECTURE no se modificó: la deuda de §6.2 quedó resuelta y no se incorpora a sus limitaciones. Los documentos sin commit preexistentes (`CONCURRENCIA-CONSISTENCIA-IDEMPOTENCIA.md`, `DEMO-EXAMEN-CONSISTENCIA.md`, `SQL-DEMO-CONSISTENCIA.sql`, evidencias del 7 de diciembre y `scripts/check-consistency.py`) no se modificaron. Su afirmación de que el deadlock produce un 503 transitorio sin cambios de implementación queda superada por §6.1 a partir de la corrección.

## 10. Estado final de los contenedores

- **`cc-own-rentals`:** 17 servicios en ejecución y saludables (`rabbit-init` finalizado con 0). Sólo `rentals-1` y `customers-1` se recrearon, con `7cc7d6a`; los otros 16 contenedores conservan su identificador. Prometheus recargó sus reglas sin reiniciarse. Puertos sin cambios: gateway 64591, web 64592, PostgreSQL 59100, Grafana 3000, Prometheus 9090, Jaeger 64590, RabbitMQ 60895.
- **`cc-final-audit-20261207`:** proyecto aislado de esta auditoría con ambas correcciones; servicios restaurados a su configuración original (Clientes con la política de reintentos por defecto). Se detiene al finalizar sin eliminar volúmenes; puede eliminarse por completo con `docker compose -p cc-final-audit-20261207 down -v` desde `tmp/final-audit-20261207`, ya que no contiene datos del proyecto.
- **`cc-startup-audit-20261207`:** proyecto aislado preexistente; no se utilizó ni modificó.

## 11. Comparación con el enunciado

El enunciado está disponible localmente en `Enunciado TP Final.md`. Estado según la evidencia de esta auditoría; "no verificado aquí" no implica incumplimiento.

| Requisito | Estado |
| --- | --- |
| 2.1 Tres microservicios, gateway y dos patrones | Cumplido: Clientes, Flota, Alquileres, Empleados y gateway operativos; capas y hexagonal (ADR-002) |
| 2.2 Frontend para todas las funcionalidades | Recorridos de cliente y operador verificados con servicios reales; la cobertura total de funcionalidades no se auditó aquí |
| 2.3 Balanceo con dos instancias y observación | Dos réplicas observadas por `X-Service-Instance` en el smoke |
| 2.5 Síncrona y asíncrona | Plazos y errores verificados; eventos, idempotencia, reintentos diferidos, DLQ con motivo y reproceso verificados (§15) |
| 2.6 Búsqueda y retraso tolerable | Frescura < 5 s bajo carga verificada |
| 2.7 Caché con métricas | Comparación equivalente completada (§5.3) |
| 2.8 Consistencia, relacional y no relacional | PostgreSQL y MongoDB; reservas sin duplicación ni pérdida; deadlocks corregidos |
| 2.9 Resiliencia y POSTMORTEM | Protecciones verificadas, incluida la caída de la base de Clientes; POSTMORTEM actualizado |
| 2.10 Observabilidad | Logs, trazas y métricas utilizados en el diagnóstico; alertas y paneles del historial verificados (§15) |
| 2.11 Testing unitario, integración y carga | 262 + 81 pruebas, integración real por servicio (incluida RabbitMQ para el historial) y cargas documentadas |
| 2.12 Puesta en marcha y secretos | `cmd/localup` levantó un entorno limpio; secretos fuera de Git |
| 4 Integración entre grupos | Pendiente de coordinación (§13) |
| Despliegue en la nube con URL pública | No verificado aquí |

## 12. Evaluación de preparación para la entrega

- **Listo con evidencia local:** dominio de alquileres de punta a punta, seguridad de sesiones y roles, concurrencia e idempotencia, mensajería con deduplicación, búsqueda, caché, resiliencia ante caídas, pruebas automatizadas y arranque local.
- **Antes de integrar en `main`:** revisar mediante pull request las correcciones de la agenda y del historial (cambios de comportamiento de concurrencia y de mensajería), y ejecutar la CI tras el push.
- **Riesgo resuelto:** la pérdida silenciosa del historial (§6.2) quedó corregida y redesplegada en `cc-own-rentals`.
- **Sin verificar por ejecución:** los scripts `.ps1` modificados (§15.3) requieren PowerShell 7, no instalado en este equipo.
- **Fuera del alcance de esta auditoría:** despliegue público, integración real con Hospital y Gimnasio y aceptación de la cátedra.

## 13. Pendientes de integraciones externas

### Hospital (consumo de Turnos para socios)

- No se contactó el servicio real ni se descargó el código del proveedor; `TestCarCrudsConsumesUnmodifiedHospitalAppointments` quedó omitida (SKIP).
- Pendientes registrados en [INTEGRACIONES](INTEGRACIONES.md): aceptación formal del hospital (EXT-07); alta, identidad y habilitación de empleados como pacientes (EXT-08); pertenencia de turnos previos al contrato de socios (EXT-09); ensayo conjunto y jornada de fallas controladas del proveedor.

### Gimnasio (consumo de la lista de empleados propia)

- No se contactó el sistema del gimnasio. `checkshared` verificó la capacidad propia en el entorno local.
- Pendientes registrados: aceptación del contrato 0.4.0 y del mecanismo de devolución de membresías, uso y costos (EXT-03, EXT-04); semántica de uso y costos (EXT-05, EXT-06); población e identificadores compartidos (EXT-01, EXT-02); ensayo conjunto con el productor del gimnasio.

## 14. Estado de Git

- Rama `feature/auth-security-improvements`, sobre `c3b50af` y con estos commits locales: `cf33f02` (agenda por vehículo y auditoría), `508a803` (estado de Git del informe), `bc32321` (prueba de bloqueo por vehículo), `7cc7d6a` (reintentos diferidos del historial, reproceso, alertas, herramientas configurables, ADR-004 y ADR-016) y un commit final con este informe. **Sin push**.
- `main` no se modificó: la rama local sigue en `cc48d97`, movida por última vez el 12 de noviembre.
- Quedan sin commit, intactos, los cambios previos del equipo: la nota local de `docs/adr/ADR-004-consistencia-concurrencia.md` (el commit `7cc7d6a` registra la revisión nueva sin esa nota, que permanece en la copia de trabajo), `docs/CONCURRENCIA-CONSISTENCIA-IDEMPOTENCIA.md`, `docs/DEMO-EXAMEN-CONSISTENCIA.md`, `docs/SQL-DEMO-CONSISTENCIA.sql`, cuatro evidencias `docs/evidence/*-2026-12-07.*` y `scripts/check-consistency.py`.

## 15. Correcciones autorizadas del 7 de diciembre

Después de la auditoría, el equipo autorizó: corregir el historial combinando las alternativas (a) y (b) de §6.2; revisar la corrección de la agenda; actualizar ADR-004 y ADR-016; volver configurables las herramientas atadas a un proyecto o a puertos fijos; y, tras verificarlo todo en el entorno aislado, redesplegar sólo los servicios propios afectados en `cc-own-rentals`. Las evidencias usan el prefijo `correccion-` (aislado) o `redespliegue-vivo-` (en vivo).

### 15.1 Historial de Clientes: reintentos diferidos, cola de fallidos y reproceso

La decisión y sus alternativas se registran en la [revisión de ADR-016](adr/ADR-016-comunicacion-v2.md#revisión--7-de-diciembre-de-2026-reintentos-diferidos-del-historial).

| Aspecto | Implementación |
| --- | --- |
| Clasificación | SQLSTATE de clases 22 (datos) y 23 (integridad) son permanentes; el resto (conexión, `55000`, `57P01`, plazo vencido) es transitorio. Un cuerpo fuera del contrato `RentalCompleted.v1` es `invalid_contract` |
| Reintento | Un intento por entrega con plazo de 2 s. Ante una falla transitoria, la copia se publica con confirmación del broker en `customers.rental-history.retry.<ms>` (TTL que la devuelve a la cola principal) y recién entonces se confirma el original. Sin ciclos inmediatos ni esperas dentro del proceso |
| Límites | Por defecto 5 s, 15 s, 30 s, 1 min, 2 min y 5 min: 7 intentos en unos 9 min. Configurable con `HISTORY_RETRY_DELAYS` (1 a 10 esperas de 1 s a 1 h); un valor inválido impide el arranque |
| Cola de fallidos | `customers.rental-history.failed` (durable) recibe inválidos, permanentes y transitorios agotados, con `x-carcruds-failure-reason`, intentos, último código de error y fecha. La cola principal conserva sus argumentos; no hizo falta recrearla |
| Idempotencia | Sin cambios: `customer_inbox` y el historial se escriben en una transacción y la unicidad por `reservation_id` se mantiene. Reintentos, reentregas y reprocesos no duplican |
| Observabilidad | Métricas `customers_history_messages_total{outcome}`, `customers_history_dead_letters_total{reason}`, `customers_history_queue_messages{queue}` y `customers_history_consumer_up`; alertas `HistorialMensajesFallidos`, `HistorialReintentosAgotados` (crítica), `HistorialReintentosPendientes` y `ConsumidorHistorialDesconectado`; cinco paneles en «Car Cruds · Operación» |
| Reproceso | `cmd/historyreplay` ([procedimiento](../cmd/historyreplay/README.md)): inspección por defecto, reproceso con `-apply` (todos o por `-event-id`), copias confirmadas antes de retirar el original, sólo loopback y sin imprimir credenciales. Los inválidos nunca se reprocesan; `-discard-invalid` exige `-output` para conservar su contenido |
| Pruebas nuevas | Unitarias (clasificación, decisión, esperas, encabezados); integración con RabbitMQ y PostgreSQL reales (recuperación, duplicado, inválido, permanente, agotamiento, inspección, reproceso filtrado y descarte); escenarios `history-outage`, `history-invalid`, `history-exhaustion` y `history-alerts-clear` en `cmd/auditcheck`. La CI exporta `TEST_AMQP_URL` |

Archivos: `services/customers/data/{history,consumer,history_replay,postgres}.go` y sus pruebas, `cmd/customers/main.go`, `cmd/historyreplay/`, `compose.yaml`, `infra/prometheus/alerts.yml`, `infra/grafana/dashboards/car-cruds.json`, `.github/workflows/ci.yml`, `cmd/auditcheck/`.

### 15.2 Pruebas en el entorno aislado

La base `customers` se volvió indisponible con `ALTER DATABASE customers ALLOW_CONNECTIONS false` y la terminación de sus sesiones, sólo en `cc-final-audit-20261207`, verificando el puerto publicado por ese proyecto y revirtiéndolo siempre al terminar.

| Prueba | Resultado | Evidencia |
| --- | --- | --- |
| Bloqueo de 5 s de `customer_inbox` (antes FAIL, 5d) | PASS: historial aplicado a los 7,6 s; DLQ sin cambios | [bloqueo, caída 10 s, inválidos](evidence/auditoria-final-2026-12-07/correccion-aislado-historial-bloqueo-caida10s-invalidos.json) |
| Base de Clientes caída 10 s | PASS 6/6: evento en cola de espera a los 15 ms; DLQ sin cambios; historial recuperado solo, 10,1 s después de restaurar | Ídem |
| Base de Clientes caída 75 s (más que los ≈ 3,6 s de la política anterior) | PASS 8/8: reintentos a 5, 15, 30 y 60 s con `57P01`/`55000`, aplicado en el quinto intento, 35,3 s después de restaurar; `HistorialReintentosPendientes` activa a los 38 s y resuelta después; DLQ sin cambios | [caída 75 s](evidence/auditoria-final-2026-12-07/correccion-aislado-historial-caida75s.json) |
| Entrega repetida y una entrada por devolución | PASS 7/7: un evento en outbox, inbox 1, historial 1; tres reentregas del mismo evento y un evento distinto para la misma devolución sin duplicar; DLQ sin cambios | Ídem bloqueo |
| Mensajes inválidos | PASS 4/4: DLQ +3 con `invalid_contract` y un intento, métricas +3 sin reintentos y `HistorialMensajesFallidos` activa | Ídem bloqueo |
| Agotamiento y reproceso (Clientes recreado temporalmente con `HISTORY_RETRY_DELAYS=2s,4s` y restaurado después) | PASS 8/8: DLQ +1 a los 6,2 s con `retries_exhausted`, 3 intentos y último error `55000`; `HistorialReintentosAgotados` y `HistorialMensajesFallidos` activas; sin aplicación automática; reproceso a historial 1; DLQ de vuelta al valor previo; segundo reproceso y reentrega sin duplicados | [agotamiento](evidence/auditoria-final-2026-12-07/correccion-aislado-historial-agotamiento-reproceso.json) |
| Resolución de alertas | PASS 4/4: las cuatro alertas del historial volvieron a `inactive`; `HistorialReintentosAgotados` al cerrarse su ventana de 15 min (844 s) | [alertas](evidence/auditoria-final-2026-12-07/correccion-aislado-alertas-recuperacion.json) |
| `cmd/historyreplay` sobre la DLQ real | PASS: la inspección mostró el evento apartado en 5d (motivo `legacy`) y los 3 inválidos sin modificar la cola; `-apply` lo reprocesó (historial 0→1); `-discard-invalid` sin `-output` y un broker remoto se rechazaron con salida 2; el descarte con informe dejó la DLQ en 0 | [inspección](evidence/auditoria-final-2026-12-07/correccion-aislado-historyreplay-inspeccion.json), [reproceso](evidence/auditoria-final-2026-12-07/correccion-aislado-historyreplay-reproceso.json), [descarte](evidence/auditoria-final-2026-12-07/correccion-aislado-historyreplay-descarte-invalidos.json) (cuerpos sintéticos reemplazados por su tamaño) |
| Prueba de integración con RabbitMQ y PostgreSQL reales | PASS en 3 de 3 ejecuciones; borra sus colas y exchanges `test.*` | [suite completa](evidence/auditoria-final-2026-12-07/correccion-backend-go-test-race.json) |
| Regresión: `go test -race ./...`, `go vet`, Vitest y `tsc` | 262 PASS, 0 FAIL, 1 SKIP (contrato del Hospital); `go vet` sin hallazgos; 81 PASS y `tsc` correcto | Ídem |
| Seguridad, concurrencia (3 × 32) e idempotencia con Clientes nuevo | 93 PASS, 3 INFO; 0 respuestas 503 en el primer intento sobre 96 | [regresión](evidence/auditoria-final-2026-12-07/correccion-aislado-regresion-seguridad-concurrencia.json) |
| Grafana aislado | Los cinco paneles nuevos cargados por aprovisionamiento | — |

### 15.3 Concurrencia de reservas y herramientas

**Revisión de la agenda.** El bloqueo `pg_advisory_xact_lock(hashtextextended('rental-agenda\n' || vehicleId, 0))` tiene alcance de un vehículo y dura hasta el commit o el rollback de una transacción sin llamadas remotas. Se toma después del de la clave de idempotencia y siempre en ese orden, una clave y un vehículo por transacción, por lo que no introduce ciclos. Las transiciones no lo toman.

- `TestRealPostgresAgendaLockIsPerVehicle` (commit `bc32321`): mientras otra transacción retiene el bloqueo de un vehículo, la reserva de otro se confirma sin esperar y la del vehículo bloqueado no avanza hasta que se libera. Con una mutación que usa una clave global, la prueba falla («other vehicle must not wait»).
- En vivo, vehículos distintos en paralelo 4×201, reserva contra mantenimiento 1×201 y 1×409, 0 respuestas 503 en 480 solicitudes concurrentes y 0 `deadlock detected` en PostgreSQL (§15.4).
- ADR-004 incorpora la revisión en su versión 0.4, sin alterar la nota local del equipo.

**Herramientas configurables.** Los valores por defecto se mantienen (proyecto `car-cruds` y puertos de `compose.yaml`), así que la CI y el entorno estándar no cambian. Con otro proyecto, puertos y credenciales se toman de ese proyecto; si no está en ejecución, la herramienta termina sin modificar ningún servicio.

| Herramienta | Cambio | Verificación |
| --- | --- | --- |
| `cmd/messagecheck` | `-project` (puerto AMQP obtenido con `docker port`), `-env`, `-rabbitmq` coherente con el proyecto, sólo loopback; acepta el motivo nuevo `invalid_contract` y el anterior `rejected` | PASS en el aislado y en vivo; un puerto de otro proyecto y un proyecto inexistente se rechazan |
| `cmd/smoke` | `-postgres` / `SMOKE_POSTGRES_ADDR` para la comprobación de historial | Prueba unitaria; smoke en vivo con `-postgres 127.0.0.1:59100` PASS |
| `scripts/lib/target.sh`, `measure-cache.sh`, `measure-sustained.sh` | `CARCRUDS_PROJECT`/`COMPOSE_PROJECT_NAME`; exige gateway, Redis y PostgreSQL en ejecución; toma el `.env` del directorio del proyecto; rechaza un `SMOKE_GATEWAY_URL` ajeno | Seis casos de resolución correctos (aislado, en vivo en lectura, inexistente, por defecto, gateway ajeno, nombre inválido). `measure-cache.sh` sobre el aislado PASS: sólo se reinició el Redis aislado, con el `StartedAt` del Redis en vivo sin cambios ([evidencia](evidence/auditoria-final-2026-12-07/correccion-aislado-measure-cache-sh.json)) |
| `scripts/verify-resilience.ps1`, `measure-cache.ps1` | `-ProjectName` y `-EnvFile`; gateway desde el puerto del proyecto; `GATEWAY_NOT_IN_PROJECT` si `BaseUrl` no coincide | Análisis sintáctico de Windows PowerShell 5.1 sin errores. **No ejecutados:** requieren PowerShell 7, no instalado en este equipo |

### 15.4 Redespliegue en cc-own-rentals

**Preparación.** Antes de cambiar nada se registraron:

- las imágenes vigentes, etiquetadas `cc-own-rentals-{rentals,customers}:rollback-c3b50af`;
- los identificadores de los 18 contenedores;
- una instantánea de sólo lectura (id y md5 de cada fila) de reservas, agenda, outbox, idempotencia, cuentas, clientes, inbox, historial y vehículos;
- el estado de las colas (DLQ en 0).

El procedimiento de despliegue y rollback quedó escrito antes de ejecutarlo ([procedimiento](evidence/auditoria-final-2026-12-07/redespliegue-vivo-procedimiento-rollback.md)).

**Ejecución.** `docker compose -p cc-own-rentals … build rentals customers` y `up -d --no-deps --no-build --wait rentals customers`, con los mismos archivos de Compose y la etiqueta de revisión `7cc7d6a` sólo en esos dos servicios. Prometheus validó las reglas con `promtool` (9 reglas) y las recargó con SIGHUP; Grafana tomó el tablero por aprovisionamiento. No hubo migraciones. RabbitMQ recibió las seis colas de espera, y la cola principal y la de fallidos conservaron sus argumentos y su consumidor. No fue necesario el rollback.

| Verificación en vivo | Resultado | Evidencia |
| --- | --- | --- |
| Contenedores | Sólo `rentals-1` y `customers-1` cambiaron de identificador; 16 sin cambios; puertos publicados idénticos; los 17 servicios saludables | — |
| Datos inmediatamente después | Las diez instantáneas son idénticas: 73 reservas, 92 filas de agenda, 160 respuestas idempotentes, 24 eventos de outbox, 35 cuentas, 54 clientes, 26 registros de inbox, 24 entradas de historial, 50 vehículos | [preservación](evidence/auditoria-final-2026-12-07/redespliegue-vivo-preservacion-datos.json) |
| Datos después de las pruebas | Ninguna fila previa alterada ni faltante en ninguna tabla; sólo se agregaron las filas de las pruebas | Ídem |
| Smoke `-history` | PASS, 80 solicitudes; `RentalCompleted` con outbox confirmado e historial único en 31 ms; frescura 1544/1276/1283 ms | [smoke](evidence/auditoria-final-2026-12-07/redespliegue-vivo-smoke-history.txt) |
| Seguridad, concurrencia (5 × 32), idempotencia, historial y duplicados | 104 PASS, 3 INFO (límites documentados de JWT); 0 respuestas 503 en el primer intento sobre 160 | [funcional](evidence/auditoria-final-2026-12-07/redespliegue-vivo-funcional.json) |
| Concurrencia 10 × 32 | 23 PASS; 0 respuestas 503 sobre 320; 0 deadlocks en los logs de PostgreSQL | [carrera](evidence/auditoria-final-2026-12-07/redespliegue-vivo-carrera-10x32.json) |
| `checkshared` | PASS | [checkshared](evidence/auditoria-final-2026-12-07/redespliegue-vivo-checkshared.txt) |
| `messagecheck -project cc-own-rentals` | PASS: contrato inválido apartado por el consumidor con `invalid_contract` | [messagecheck](evidence/auditoria-final-2026-12-07/redespliegue-vivo-messagecheck.json) |
| Métricas y alertas | `customers_history_consumer_up` 1; colas principal, de espera y de fallidos en 0; las cuatro alertas nuevas `inactive` y saludables; Grafana con los cinco paneles | — |

Las caídas de la base de Clientes y el agotamiento de la política no se repitieron en vivo: son pruebas destructivas y se limitaron al entorno aislado.

### 15.5 Pendientes reales

- Ejecutar los `.ps1` modificados con PowerShell 7.
- Ejecutar la CI de GitHub, que requiere push (no autorizado todavía).
- Revisar las correcciones mediante pull request antes de integrarlas en `main`.
- Agregar un canal de notificación saliente para las alertas (ADR-011).
- Hospital y Gimnasio (§13) y el despliegue público.
- Decidir sobre `SOURCE_BUSY` (§6.4) y la nota local del equipo en ADR-004, que sigue sin commit.

## 16. Auditoría académica contra el enunciado oficial (7 de diciembre)

Se contrastó el proyecto con el PDF oficial del enunciado (10 páginas, secciones 1 a 7). La matriz completa, con una fila por requisito, archivos, evidencia, estado y acción, está en [CUMPLIMIENTO-ENUNCIADO](CUMPLIMIENTO-ENUNCIADO.md). El procedimiento reproducible de la defensa está en [GUIA-DEFENSA](GUIA-DEFENSA.md). No se repitieron las pruebas que ya tenían evidencia vigente.

### 16.1 Verificaciones nuevas

| Verificación | Entorno | Resultado | Evidencia |
| --- | --- | --- | --- |
| Paginación y orden de búsqueda contra Solr real: orden descendente, páginas consecutivas y página posterior al final (prueba ampliada) | Aislado | PASS | `services/fleet/solr_integration_test.go` |
| Paginación, orden, filtros y rechazos por HTTP | En vivo, sólo lectura | 8/8 PASS | [vivo-busqueda-paginacion-orden.json](evidence/cumplimiento-2026-12-07/vivo-busqueda-paginacion-orden.json) |
| Cobertura del backend con dependencias reales | Aislado | 262 PASS, 0 FAIL, 1 SKIP; 66,4 % de servicios e `internal/` | [cobertura-backend.json](evidence/cumplimiento-2026-12-07/cobertura-backend.json) |
| Paneles de balanceo de Flota en Grafana | En vivo | Tablero versión 3 cargado; `fleet-a` y `fleet-b` con 0,359 sol./s cada una | `infra/grafana/dashboards/car-cruds.json` |
| Patrones internos por dependencias `import` | Código | Capas (Clientes por paquetes; Flota por archivos) y Hexagonal (Alquileres y Empleados) | [ADR-002](adr/ADR-002-arquitectura-interna.md) |

### 16.2 Correcciones documentales

- `contracts/README.md` indicaba Empleados 0.4.0 y Clínica 0.3.0 (vigentes: 0.5.0 y 0.4.0) y la URL pública como pendiente.
- `API.md` afirmaba que el mantenimiento no admite `Idempotency-Key` ni consulta; el código y el contrato admiten ambas.
- `ARCHITECTURE.md` (0.7) y el índice de ADR (0.6) describían el estado del 8 y 11 de noviembre: cinco alertas, identidad por tokens de aplicación, reproceso y evidencia faltantes.
- `POSTMORTEM.md`: cada acción de mejora conserva el estado original y suma el estado al 07/12.
- Revisiones fechadas en ADR-010 (`SOURCE_BUSY` se conserva), ADR-011 (objetivos de servicio y criterios de alerta, sin canal de notificación), ADR-013 (límites medidos y costos sin precios inventados) y ADR-022 (contexto y alternativas). Se agregaron notas en ADR-002, ADR-012 y ADR-018.
- `DESPLIEGUE.md` §6.J agrega el procedimiento, **no ejecutado**, para actualizar Azure de `309a443` a la revisión final, con variables JWT, migraciones aditivas y vuelta atrás.
- README: estado de la rama frente a `main` y a Azure, y enlaces a la matriz y a la guía.

### 16.3 Estado de los pendientes de §15.5

| Pendiente | Estado |
| --- | --- |
| Canal de notificación de alertas | Decidido no agregarlo ([ADR-011](adr/ADR-011-observabilidad.md)) |
| `SOURCE_BUSY` | Se conserva, con justificación ([ADR-010](adr/ADR-010-resiliencia.md)) |
| Scripts para PowerShell 7 | Resuelto en §17 |
| Cobertura del frontend | Resuelto en §17 |
| CI, pull request e integración en `main` | Pendientes; no se hizo push |
| Hospital, Gimnasio y Azure | Pendientes externos; no se contactaron ni se desplegó |
| Nota local del equipo en ADR-004 | Incorporada junto con el material de consistencia del equipo, con aclaraciones fechadas; `check-consistency.py` se repitió sobre la versión actual con 29/29 PASS y ningún 503 en las carreras ([evidencia](evidence/consistencia-http-postgresql-2026-12-07-cf33f02.json)) |

## 17. PowerShell 7 y cobertura del frontend (7 de diciembre, autorizado)

### 17.1 Scripts de PowerShell 7

PowerShell 7.7.0 se instaló con `winget install --id Microsoft.PowerShell --source winget --exact`. Es el paquete oficial, firmado por Microsoft Corporation. Windows PowerShell 5.1.26100 sigue disponible. Los dos scripts detienen dependencias, por eso se ejecutaron sólo contra `cc-final-audit-20261207`. Antes se verificó el proyecto y el puerto del gateway (127.0.0.1:62190).

```text
pwsh -NoProfile -File ./scripts/verify-resilience.ps1 -ProjectName cc-final-audit-20261207 -EnvFile ./tmp/final-audit-20261207/.env -ReportPath tmp/academic/ps7-verify-resilience.json
pwsh -NoProfile -File ./scripts/measure-cache.ps1 -ProjectName cc-final-audit-20261207 -EnvFile ./tmp/final-audit-20261207/.env -DurationSeconds 5
```

| Script | Resultado | Detalle | Evidencia |
| --- | --- | --- | --- |
| `verify-resilience.ps1` | PASS, 76,8 s, 11/11 pasos | Ambas réplicas observadas. Con `fleet-b` detenida: 3 respuestas 503 `SERVICE_UNAVAILABLE` del gateway durante la detección pasiva (el límite del script es 3; coincide con D12) y luego 12 lecturas consecutivas en `fleet-a`. `fleet-b` vuelve a recibir tráfico a los 9,6 s. Sin Redis, la ficha y la disponibilidad responden. Sin RabbitMQ, el vehículo se crea y no aparece en el índice; al volver el broker se indexa en 15,1 s. Sin Solr, la búsqueda da 503 `SEARCH_UNAVAILABLE` y la ficha y la disponibilidad siguen respondiendo. Las 4 dependencias se restauraron y quedaron saludables; los 2 vehículos de prueba quedaron inactivos | [ps7-verify-resilience-aislado.json](evidence/cumplimiento-2026-12-07/ps7-verify-resilience-aislado.json) |
| `measure-cache.ps1` | PASS, 39,4 s | En caliente: 7975 aciertos, 0 fallos y 0 lecturas de fichas a MongoDB. Con 1 y 8 trabajadores: 237 y 1356 sol./s, p95 de 7,7 y 10,1 ms. Con Redis detenido: 6191 lecturas a MongoDB, 18 errores de caché antes de abrir el breaker y todas las respuestas 200; 106 y 1119 sol./s, p95 de 10,5 y 12,0 ms. Redis quedó restaurado | [ps7-measure-cache-aislado.json](evidence/cumplimiento-2026-12-07/ps7-measure-cache-aislado.json) |

No hubo errores en los scripts, así que no se modificaron.

### 17.2 Cobertura del frontend

Se instaló `@vitest/coverage-v8` **5.1.0** como dependencia de desarrollo exacta. Es la versión que exige `vitest` 5.1.0 como dependencia par.

- `package-lock.json` agrega 11 paquetes. Sólo cambia una versión existente: `@babel/helper-validator-identifier` pasa de 7.29.7 a 7.29.17, porque el nuevo `@babel/types` 7.29.17 exige `^7.29.17`. Es una dependencia de desarrollo, y `@babel/code-frame` (`^7.29.7`) sigue satisfecha.
- `vite.config.ts` define la cobertura (v8, `src/**`, sin pruebas) y `package.json` agrega el script `coverage`.
- `coverage/` se ignora en Git y en la imagen.

| Métrica | Medición inicial | Con las pruebas nuevas |
| --- | --- | --- |
| Sentencias | 71,87 % | 75,63 % (1186/1568) |
| Ramas | 72,20 % | 74,96 % (1192/1590) |
| Funciones | 70,52 % | 73,79 % (338/458) |
| Líneas | 73,18 % | 77,26 % (1115/1443) |

La medición inicial mostró dos reglas críticas sin pruebas:

- `operator/Booking.tsx` (40 %): conservar la `Idempotency-Key` ante un resultado incierto, reutilizarla al recuperar, descartarla ante 409 o 422, y rechazar una respuesta de otro cliente.
- `operator/Accounts.tsx` (4 %): enviar `expectedRole` y avisar que debe conservarse al menos un administrador.

Se agregaron `Booking.test.tsx` (5 casos) y `Accounts.test.tsx` (2 casos). Cuatro mutaciones temporales del código de producción las hicieron fallar (2, 2, 1 y 1 pruebas fallidas), y el código quedó restaurado. Resultado final: Vitest con 88 pruebas aprobadas, 2 omitidas y 0 fallidas; `tsc --noEmit` correcto; `vite build` correcto. El detalle por archivo está en [cobertura-frontend.json](evidence/cumplimiento-2026-12-07/cobertura-frontend.json) y en [CUMPLIMIENTO-ENUNCIADO](CUMPLIMIENTO-ENUNCIADO.md#cobertura-de-pruebas).

### 17.3 Entorno `cc-own-rentals`

No se ejecutó ninguna acción destructiva sobre `cc-own-rentals`. Antes y después de estas verificaciones se tomó el recuento exacto de las 17 tablas de `customers`, `rentals` y `employees`, de los vehículos de MongoDB (81) y de los seis volúmenes. **Ambos recuentos son idénticos**: por ejemplo, `rental_reservations` 102, `rental_agenda` 123, `customers` 62, `customer_rental_history` 25 y `employees` 12.

Al terminar, los 17 contenedores estaban en ejecución: todos los que tienen chequeo de salud figuraban como saludables, y `fleet-lb` y `jaeger` no tienen chequeo. La búsqueda por el gateway respondió 200 y la interfaz web también.

