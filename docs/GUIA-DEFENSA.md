# Guía de defensa — presentación grupal y defensa individual

| Campo | Valor |
| --- | --- |
| Fecha | 7 de diciembre de 2026 |
| Revisión | Rama `feature/auth-security-improvements` (ver [CUMPLIMIENTO-ENUNCIADO](CUMPLIMIENTO-ENUNCIADO.md)) |
| Alcance | Procedimiento reproducible para demostrar cada entregable de las páginas 8 y 9 del enunciado |

Cada paso indica su comando, el resultado esperado y la evidencia ya registrada. Las marcas significan:

- **[local]**: se ejecuta sin sistemas externos.
- **[aislado]**: detiene o altera dependencias, así que se ejecuta sólo en un proyecto Compose con nombre `cc-final-audit-*`; `auditcheck` rechaza los escenarios destructivos con otro nombre.
- **[externo]**: depende del Gimnasio, del Hospital, de GitHub o de Azure.

Los comandos son para Git Bash o una consola POSIX. Las credenciales se leen del `.env` y nunca se muestran en pantalla.

## 0. Preparación (antes de la defensa)

```bash
# Entorno aislado con puertos aleatorios de loopback; no toca el entorno habitual.
PROJ=cc-final-audit-defensa
go run ./cmd/localup -project $PROJ -override compose.isolated.yaml -wait-timeout 600   # incluye frontend y observabilidad
GW=http://$(docker port $PROJ-gateway-1 8080 | head -1)
PG=$(docker port $PROJ-postgres-1 5432 | head -1)
AMQP=$(docker port $PROJ-rabbitmq-1 5672 | head -1)
go build -o tmp/defensa/auditcheck.exe ./cmd/auditcheck
```

`localup` genera `.env` si falta, con credenciales aleatorias y claves JWT, y espera a que todo esté saludable. Prometheus, Grafana y Jaeger se publican en los puertos que muestra `docker compose -p $PROJ ps`.

Si se usa el entorno habitual (`car-cruds` o `cc-own-rentals`), no ejecutar escenarios destructivos. Para terminar: `docker compose -p $PROJ ... stop`. **No usar `down -v`**, porque borra los volúmenes.

## 1. Operación crítica: reserva, concurrencia e idempotencia [local]

| Qué mostrar | Comando | Resultado esperado | Evidencia vigente |
| --- | --- | --- | --- |
| Carrera por el mismo vehículo y período | `tmp/defensa/auditcheck.exe -gateway $GW -postgres $PG -scenarios concurrency -rounds 3 -requests 32` | Por ronda, 1 respuesta 201 y 31 respuestas 409 `VEHICLE_UNAVAILABLE`; 0 respuestas 503; 1 fila en `rental_reservations` y en `rental_agenda` | [auditoría §15.3](AUDITORIA-FINAL.md#153-concurrencia-de-reservas-y-herramientas) |
| Idempotencia | `... -scenarios idempotency -same-key 12` | 12 respuestas 201 con el mismo `id`; la misma clave con otro cuerpo da 409 `IDEMPOTENCY_KEY_REUSED` | Ídem |
| Garantía en la base | `go test -count=1 -run 'TestRealPostgres(ManyConcurrent\|AgendaLockIsPerVehicle\|ConcurrentSameKey)' ./services/rentals/adapters/postgres` con `TEST_RENTALS_DATABASE_URL` apuntando a `$PG` | PASS. La restricción GiST impide superposiciones aunque falle la aplicación | [ADR-004](adr/ADR-004-consistencia-concurrencia.md) |
| Reglas de dominio | `go test ./services/rentals/domain ./services/rentals/application` | PASS: períodos, transiciones de estado, precio congelado, nueva consulta de idempotencia | — |

Explicación breve: la reserva valida al cliente activo y la tarifa autoritativa, y luego, en una transacción, bloquea la agenda del vehículo, inserta la reserva y la entrada de agenda (exclusión GiST) y guarda la respuesta idempotente. La pérdida de la respuesta se resuelve repitiendo la misma `Idempotency-Key`.

## 2. Pruebas [local]

```bash
# Unitarias (sin dependencias).
go test -count=1 ./services/... ./internal/...

# Integración contra dependencias reales del entorno aislado (las que no tienen variable se omiten).
export TEST_RENTALS_DATABASE_URL=... TEST_CUSTOMERS_DATABASE_URL=... TEST_DATABASE_URL=...   # PostgreSQL en $PG
export TEST_MONGODB_URI=... TEST_REDIS_ADDR=... TEST_SOLR_URL=... TEST_AMQP_URL=...
go test -race -count=1 -timeout 600s ./...

# Cobertura.
go test -count=1 -covermode=atomic -coverpkg=./services/...,./internal/... -coverprofile=tmp/defensa/cover.out ./services/... ./internal/... ./integration/... ./cmd/gateway/...
go tool cover -func=tmp/defensa/cover.out | tail -1

# Frontend, con cobertura por archivo, función, línea y rama.
cd frontend && npm run coverage && npx tsc --noEmit
```

Resultado registrado el 07/12/2026: el backend dio 262 PASS, 0 FAIL y 1 SKIP, con cobertura total de 66,4 % ([detalle](evidence/cumplimiento-2026-12-07/cobertura-backend.json)). El frontend dio 88 PASS, con 75,6 % de sentencias y 77,3 % de líneas ([detalle](evidence/cumplimiento-2026-12-07/cobertura-frontend.json)). Ejemplos de integración real:

- `TestRealBrokerHistoryRetryDeadLetterAndReplay`: RabbitMQ y PostgreSQL.
- `TestSolrRealVersionFiltersAndVisibility`: Solr, con paginación y orden.
- `TestRealPostgresAgendaLockIsPerVehicle`: PostgreSQL.

**Test de contrato [externo, en CI].** `TestCarCrudsConsumesUnmodifiedHospitalAppointments` ([integration/cliniccontract](../integration/cliniccontract/contract_test.go)) levanta el código sin modificar del Hospital, fijado en `c0b65f4`, con claves ficticias. Se muestra en la ejecución de la CI del pull request. Localmente queda omitido, porque necesita el repositorio del proveedor. No contacta el Hospital real.

## 3. Balanceo de carga [local]

```bash
for i in $(seq 1 10); do curl -s -o /dev/null -D - "$GW/v1/vehicles/auto-001" -H "Authorization: Bearer <token client>" | grep -i x-service-instance; done
```

- Esperado: `fleet-a` y `fleet-b` alternados.
- En Grafana, tablero «Car Cruds · Operación», paneles «Flota: solicitudes por réplica (balanceo)» y «Flota: réplicas disponibles».
- Disponibilidad: `docker stop $PROJ-fleet-b-1` [aislado]: NGINX retira la réplica tras fallas pasivas, y el panel de disponibles muestra `fleet-b` caída. Después `docker start $PROJ-fleet-b-1`. El ensayo completo y automatizado (balanceo, retirada, recuperación, Redis, RabbitMQ y Solr) es `pwsh -File ./scripts/verify-resilience.ps1 -ProjectName $PROJ -EnvFile <.env del proyecto>`, que restaura todo al terminar ([evidencia](evidence/cumplimiento-2026-12-07/ps7-verify-resilience-aislado.json)).
- Límite que se debe explicar: la detección es pasiva y puede dejar respuestas 503 aisladas durante la retirada ([D12](adr/ADR-012-balanceo-carga.md)).

## 4. Falla controlada de una dependencia propia [aislado]

| Ensayo | Comando | Esperado |
| --- | --- | --- |
| Base de Clientes caída durante una devolución | `tmp/defensa/auditcheck.exe -gateway $GW -postgres $PG -rabbitmq $AMQP -project $PROJ -prometheus http://<prometheus> -scenarios history-outage -outage 75s` | Reintentos a 5, 15, 30 y 60 s; alerta `HistorialReintentosPendientes`; historial aplicado solo tras restaurar; la cola de fallidos no cambia |
| Mensajes inválidos y reproceso | `... -scenarios history-invalid` y luego `go run ./cmd/historyreplay -env .env -rabbitmq $AMQP` (inspección) y `-apply` | La cola de fallidos crece con el motivo `invalid_contract`; el reproceso aplica los válidos una sola vez |
| Redis caído | `docker stop $PROJ-redis-1`, consultar una ficha y luego `docker start` | La ficha se sirve desde MongoDB; abre el circuit breaker y se activa `CacheFlotaSinRedis` |
| Réplica de Flota caída | Paso 3 | Las lecturas continúan en la réplica restante |

El ensayo formal, con impacto, línea temporal, detección, respuesta, causa y acciones, está en [POSTMORTEM](POSTMORTEM.md). Los resultados de las caídas del 07/12 están en la [auditoría §15.2](AUDITORIA-FINAL.md#152-pruebas-en-el-entorno-aislado).

## 5. Carga y capacidad [local]

```bash
go run ./cmd/load -gateway $GW -concurrency 1,8,32,64,128 -duration 10s
tmp/defensa/auditcheck.exe -gateway $GW -scenarios load -load-path /v1/vehicles/auto-001 -load-levels 32,64,128 -load-duration 15s
```

Lectura de resultados ([D13](adr/ADR-013-capacidad-costos.md#revisión--7-de-diciembre-de-2026-resultados-actualizados-límites-y-costos)):

- El límite principal es la admisión del gateway, con 64 solicitudes en vuelo; por encima responde 503 de forma controlada.
- Con 256 en vuelo, el rendimiento sube un 37 % y aparece el límite de Alquileres.
- Las alternativas de escalado no medidas se presentan como no medidas.
- La capacidad de Azure no se midió y no debe afirmarse.

## 6. Observabilidad [local]

| Señal | Cómo mostrarla |
| --- | --- |
| Logs | `docker logs $PROJ-rentals-1 --since 5m` muestra JSON con `request_id`, `trace_id`, `span_id`, `service` e `instance`. Se toma el `X-Request-ID` de una respuesta y se busca en los logs del gateway y de Alquileres |
| Métricas | Prometheus: `sum by (service) (rate(car_cruds_http_requests_total[1m]))` |
| Trazas | Jaeger: servicio `gateway`, operación `POST /v1/reservations`, con spans de gateway, Alquileres, Clientes y Flota ([evidencia](evidence/trace-reservation-2026-11-08.json)) |
| Tablero | Grafana, tablero «Car Cruds · Operación»: tráfico, errores, latencia, caché, historial y balanceo |
| Alerta | Detener `fleet-b` [aislado] activa `ServicioCaido` en menos de 1 minuto (Prometheus → Alerts); al iniciarla se resuelve. Objetivos y criterios en [D11](adr/ADR-011-observabilidad.md#revisión--7-de-diciembre-de-2026-objetivos-de-servicio-y-criterios-de-alerta) |
| POSTMORTEM | [POSTMORTEM](POSTMORTEM.md), con el estado de las acciones al 07/12 |

## 7. Búsqueda y caché [local]

- Búsqueda: `GET $GW/v1/vehicles?category=rural&sort=price_desc&page=1&pageSize=4`. Muestra filtros, orden y paginación. Con `pageSize=101` o `sort=brand` responde 400 ([evidencia](evidence/cumplimiento-2026-12-07/vivo-busqueda-paginacion-orden.json)).
- Frescura: `auditcheck -scenarios freshness`, con un máximo de 5 s; el valor medido bajo carga fue 1,32 s.
- Caché: paneles de aciertos y lecturas a MongoDB. En caliente, las lecturas de fichas a MongoDB caen a cero ([D7](adr/ADR-007-cache.md)).

## 8. Falla controlada del proveedor

**Simulada [local].** Las pruebas del adaptador usan un servidor HTTP falso que reproduce timeout, error de transporte, 5xx, cuerpo inválido y 429:

```bash
go test -count=1 -v -run 'TestProviderFailuresStayUnknownAndWritesAreNotRetried|TestUncertainOutcomesStayUnavailableAndExplainTheCause|TestUnreachableHospitalIsLoggedAsTransport|TestUsageFailuresNeverInventBilling' ./services/employees/adapters/clinic
```

Esperado: el resultado queda `unknown`, no se reintenta la escritura y no se inventan turnos ni facturación.

Para mostrarlo en la interfaz [aislado], se recrea Empleados con un proveedor inalcanzable. La clave es ficticia y no se contacta al Hospital:

```bash
CLINIC_BASE_URL=http://10.255.255.1/v1 CLINIC_ALLOW_HTTP=true CLINIC_API_KEY=clave-ficticia-demo CLINIC_TIMEOUT=2s \
  docker compose -p $PROJ -f compose.yaml -f compose.frontend.yaml -f compose.isolated.yaml up -d --no-deps --force-recreate --wait employees
```

- Pasos: en Personal → Hospital, vincular un empleado activo y enviar un turno.
- Esperado: tras 2 s, la interfaz informa que el Hospital no respondió y la intención queda pendiente de verificación.
- Restaurar: repetir el comando sin esas variables.
- **Este recorrido de interfaz no se ejecutó en la auditoría del 07/12.** Lo respaldan las pruebas del adaptador.

**Real [externo].** La caída del proveedor real se demuestra sólo en la jornada acordada con el Hospital. No se debe presentar la simulación como una prueba conjunta.

## 9. Integraciones [externo]

| Integración | Qué se puede mostrar | Qué depende de otros |
| --- | --- | --- |
| Gimnasio consume la lista de empleados | `go run ./cmd/checkshared -url $GW -env .env`: 401 sin credencial, 403 con otro rol, lista mínima paginada. Contrato en [employees-openapi.json](contracts/employees-openapi.json) y publicado en Azure | Aceptación desde el backend del Gimnasio ([prueba conjunta](contracts/INTEGRACION_GIMNASIO.md#prueba-conjunta)) |
| Car Cruds consume turnos del Hospital | Turno real del 10/11/2026 ([evidencia](evidence/hospital-live-2026-11-10.json)); test de contrato en la CI | Ensayo de falla conjunto y credenciales vigentes del proveedor |
| Azure | URL pública verificada el 11/11 con `309a443` | Actualización a la revisión final ([DESPLIEGUE §6.J](DESPLIEGUE.md#j-actualizar-la-vm-a-la-revisión-final-de-la-rama-featureauth-security-improvements-preparado-no-ejecutado)) |
| GitHub | Pull requests, CI y repositorio público | Integración de esta rama en `main` |

## 10. Preguntas probables y dónde está la respuesta

| Pregunta | Respuesta breve | Documento |
| --- | --- | --- |
| ¿Por qué dos estilos? | Capas en servicios de lectura y CRUD simples; hexagonal donde hay reglas y adaptadores intercambiables | [ADR-002](adr/ADR-002-arquitectura-interna.md) |
| ¿Qué pasa si se pierde la respuesta de una reserva? | Se repite con la misma clave y se obtiene la misma reserva | [ADR-004](adr/ADR-004-consistencia-concurrencia.md) |
| ¿Por qué un 503 `SOURCE_BUSY`? | Protege a MongoDB con 32 lecturas por réplica; se observó en el 0,009 % de las solicitudes con Redis caído | [ADR-010](adr/ADR-010-resiliencia.md) |
| ¿Qué pasa con un mensaje que no se puede procesar? | Reintentos diferidos, cola de fallidos con motivo, alerta y `historyreplay` | [ADR-016](adr/ADR-016-comunicacion-v2.md) |
| ¿Por qué no hay notificaciones por correo? | El enunciado pide alerta y tablero; un canal adicional no aporta a la evaluación | [ADR-011](adr/ADR-011-observabilidad.md) |
| ¿Cuánto cuesta? | Estimación de AWS histórica; la VM de Azure real sin precio registrado | [ADR-013](adr/ADR-013-capacidad-costos.md) |
| ¿Por qué ya no se valida la licencia? | Cambio de alcance del 06/12 decidido por el responsable del proyecto; pendiente de confirmación docente | [ADR-023](adr/ADR-023-retirada-licencias.md) |

Para una demostración más detallada de consistencia con consultas SQL en vivo, se puede usar [DEMO-EXAMEN-CONSISTENCIA](DEMO-EXAMEN-CONSISTENCIA.md) con `scripts/check-consistency.py` y `docs/SQL-DEMO-CONSISTENCIA.sql`. El verificador sólo acepta proyectos `cc-startup-audit-*`. Con la versión actual dio 29/29 PASS y ningún 503 en las carreras ([evidencia](evidence/consistencia-http-postgresql-2026-12-07-cf33f02.json)).
