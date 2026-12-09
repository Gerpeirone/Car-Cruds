# Car Cruds

> **Estado al 07/12/2026 (defensa individual):** hay tres revisiones distintas en uso.
>
> - La rama `feature/auth-security-improvements` contiene la versión auditada: retirada de licencias, serialización de la agenda, reintentos diferidos del historial con reproceso, nueve alertas y balanceo visible en Grafana.
> - `main` (`8f43bf5`) llega hasta la autenticación JWT (PR #19).
> - Azure sigue en `309a443`.
>
> La integración en `main` y la actualización de Azure están pendientes de aprobación del equipo ([DESPLIEGUE §6.J](docs/DESPLIEGUE.md#j-actualizar-la-vm-a-la-revisión-final-de-la-rama-featureauth-security-improvements-preparado-no-ejecutado)). El cumplimiento requisito por requisito está en [CUMPLIMIENTO-ENUNCIADO](docs/CUMPLIMIENTO-ENUNCIADO.md), y el procedimiento de demostración en [GUIA-DEFENSA](docs/GUIA-DEFENSA.md).

> **Cierre de la entrega 3 — 11/11/2026:** `main` `309a443` está desplegado en Azure (<https://57-156-56-201.sslip.io>) y aprobó todos los trabajos de GitHub Actions. El [estado del despliegue](#estado-del-despliegue) distingue lo verificado en Azure de lo probado en CI y laboratorio. La matriz del enunciado está en [ENTREGA-3](docs/ENTREGA-3.md). Los avisos de etapas anteriores se conservan en los documentos fechados y en el historial de Git.

**Sistema de gestión de alquiler de vehículos**<br/>
Trabajo Práctico Integrador · Arquitectura de Software 2026<br/>
Universidad Católica de Córdoba · Facultad de Ingeniería

| Campo | Valor |
| --- | --- |
| Versión documental | 0.6 |
| Fecha de revisión | 9 de diciembre de 2026 |
| Estado | Rama `feature/auth-security-improvements` auditada; `main` `309a443` desplegado en Azure; integración en `main`, actualización de Azure y aceptación desde el backend de Gimnasio pendientes |
| Hito | Defensa individual (examen final); antes, presentación grupal del 11 o 13 de noviembre de 2026 |
| URL pública | <https://57-156-56-201.sslip.io> |
| Equipo | Alterman, Ivo · Peirone, German · Grbavac, Darko |
| Repositorio | [Gerpeirone/Car-Cruds](https://github.com/Gerpeirone/Car-Cruds) |

## Presentación

Car Cruds administra el alquiler de autos de una concesionaria: catálogo, búsqueda, disponibilidad, reserva, retiro y devolución. Alquileres controla la agenda, congela el precio acordado y evita asignaciones superpuestas. Un vehículo todavía no devuelto impide otro retiro, incluso después del fin planificado.

**Objetivo:** que dos clientes nunca obtengan el mismo auto en períodos superpuestos y que un reintento no duplique ni pierda una reserva, aun con varias instancias y fallas parciales.

**Flujo principal**

1. El cliente se registra o inicia sesión en la interfaz web. El gateway verifica el JWT.
2. Busca vehículos en Solr, con filtros, orden por tarifa y paginación, y abre la ficha, que Flota sirve desde Redis o MongoDB.
3. Consulta la disponibilidad del período en Alquileres.
4. Reserva con una clave de idempotencia. Alquileres valida al cliente activo en Clientes y la tarifa autoritativa en Flota, a través del balanceador. Luego inserta agenda, reserva y respuesta en una transacción PostgreSQL protegida por exclusión de rangos ([D4](docs/adr/ADR-004-consistencia-concurrencia.md)).
5. El operador registra el retiro y la devolución. La devolución publica `RentalCompleted.v1` mediante outbox, y Clientes actualiza el historial ([D5](docs/adr/ADR-016-comunicacion-v2.md)).

La ampliación de entrega 2 incorpora Empleados y un balanceador explícito. El gimnasio del grupo de Pablo consume nuestra lista de empleados y aporta información de membresías y gastos. El hospital del grupo de Octi, denominado Clínica en el diseño, provee consultas y turnos. Empleados consume el contrato oficial del hospital: en Azure se verificaron las consultas, y un turno real reservado y confirmado el 10/11/2026 conserva su [evidencia](docs/evidence/hospital-live-2026-11-10.json). La evidencia de aceptación desde el backend del Gimnasio sigue pendiente.

Empleados administra exclusivamente personal registrado, membresías y seguimiento administrativo de turnos. Solo empleados activos pueden iniciar vinculaciones, intenciones y envíos que puedan crear turnos; la baja preserva historia y seguimiento previo. [ADR-019](docs/adr/ADR-019-consumo-turnos-socios.md) adapta el flujo existente a Turnos para socios 1.0.0. [ADR-024](docs/adr/ADR-024-consumo-turnos-ampliado.md) incorpora después el catálogo de médicos, la facturación y el rechazo `OUTSIDE_SCHEDULE`.

La [revisión del 8 de noviembre](docs/REVISION-E2-2026-11-08.md) y [PENDIENTES-E2](docs/PENDIENTES-E2.md) conservan el estado histórico de la entrega 2, incluida la falla de CI de `19c4e06`, resuelta después con MongoDB 7.0 en el runner.

## Estado disponible

| Componente | Implementación y alcance |
| --- | --- |
| Clientes | Servicio Go por capas; perfiles, habilitación e historial derivado en PostgreSQL propio |
| Flota | Servicio Go por capas; catálogo versionado en MongoDB, caché Redis, eventos e índice Solr |
| Alquileres | Servicio Go hexagonal; agenda, reservas, idempotencia durable, mantenimiento, retiro y devolución en PostgreSQL propio |
| Empleados | Servicio Go hexagonal; gestión de empleados, PostgreSQL propio y lista mínima de empleados activos |
| Gateway y balanceador | Gateway Go con autenticación y límites de concurrencia; NGINX interno distribuye a dos réplicas de Flota y resuelve sus nombres por DNS de Docker ([D12](docs/adr/ADR-012-balanceo-carga.md)) |
| Infraestructura | Docker Compose con almacenes, RabbitMQ, indexador, Jaeger, Grafana y Prometheus; imágenes fijadas por digest |
| Interfaz web | Frontend del alquiler (F3-01), panel del operador (F3-02) y Personal, Hospital y Gimnasio (F3-03) en [`frontend/`](frontend/README.md). Incluye registro y sesión de clientes para el catálogo, y **Mis alquileres**. Publicada en Azure por Caddy |
| Integraciones externas | Gimnasio: lista, estado y recepción de evidencia publicados; la aceptación desde su backend está pendiente. Hospital: solicitud y seguimiento de turnos desde Empleados, con intención durable e informe; consultas verificadas en Azure |
| Mock de entrega 1 | Conservado en un módulo independiente; no representa la API real completa |

### Tecnologías

| Ámbito | Tecnología y versión fijada |
| --- | --- |
| Servicios, gateway e indexador | Go 1.26.1 (imagen `golang:1.26.1-alpine`), biblioteca estándar `net/http` |
| Almacenamiento | PostgreSQL 17 (Clientes, Alquileres, Empleados) y MongoDB 8 (Flota; 7.0 solo en CI) |
| Caché, mensajería y búsqueda | Redis 7 (64 MB, `volatile-lru`), RabbitMQ 4 y Apache Solr 9 |
| Balanceo y entrada | NGINX 1.30.5 interno para Flota; Caddy 2.10.2 con HTTPS en Azure |
| Observabilidad | OpenTelemetry → Jaeger 2.22.0, Prometheus 3.5.0 y Grafana 12.1.1; logs JSON con `log/slog` |
| Interfaz | React 19 con TypeScript, Vite y React Router; servida por NGINX |
| Autenticación | JWT Ed25519 y Argon2id ([ADR-022](docs/adr/ADR-022-autenticacion-jwt.md)) |
| Ejecución | Docker Compose; imágenes fijadas por digest |

El conjunto propio se ejecuta con Docker Compose, tanto en local como en Azure. Las pruebas reales, el recorrido HTTP, la persistencia tras reinicio y una traza distribuida están registrados en [el estado de implementación](docs/ESTADO-IMPLEMENTACION.md). [ENTREGA-2.md](docs/ENTREGA-2.md) conserva la cobertura de la entrega 2.

## Estado del despliegue

### Verificado en Azure — 11/11/2026

| Aspecto | Resultado |
| --- | --- |
| Revisión | La VM `vm-carcruds` ejecuta `309a443`, el mismo commit que `main` |
| Contenedores | Los 16 contenedores permanentes están en ejecución. `rabbit-init` es una tarea de inicialización que termina |
| Interfaz | <https://57-156-56-201.sslip.io> responde por HTTPS. Registro, inicio de sesión, catálogo y Mis alquileres funcionan |
| Contrato público | <https://57-156-56-201.sslip.io/contracts/employees-openapi.json> publica el OpenAPI de Empleados 0.5.0 en JSON |
| Datos | 19 vehículos en el catálogo y 16 empleados en el panel |
| Búsqueda | Solr indexa los cambios; la búsqueda, los filtros y la paginación responden |
| Integraciones | Las consultas de Hospital y Gimnasio responden |
| Balanceador | NGINX resuelve dinámicamente `fleet-a` y `fleet-b` por DNS; la auditoría del despliegue lo verificó ([D12](docs/adr/ADR-012-balanceo-carga.md)) |

### Verificado en CI y laboratorio

- GitHub Actions sobre `309a443`, 11/11/2026: [backend](https://github.com/Gerpeirone/Car-Cruds/actions/runs/43055829684) (contratos OpenAPI, pruebas y análisis estático, Docker Compose con recorrido persistente) y [frontend](https://github.com/Gerpeirone/Car-Cruds/actions/runs/43055829457) (pruebas y build) aprobados.
- Redis (caché caliente, Redis detenido y circuit breaker), RabbitMQ (consumidor idempotente y cola de fallidos), persistencia tras reinicio, balanceo y fallas controladas se probaron en CI o en entornos de laboratorio. Cada resultado conserva su fecha y revisión en [docs/evidence](docs/evidence/) y en los ADR. La evidencia documentada de estos ensayos proviene de CI y laboratorio, no de Azure; en Azure la demostración usa lecturas.

### Pendiente

- Evidencia de aceptación desde el backend del grupo de Gimnasio ([integración](docs/contracts/INTEGRACION_GIMNASIO.md#prueba-conjunta)).
- Aceptación formal del hospital y de la cátedra.

## Ejecución local

Requiere Go **1.26.1**, Docker con Compose 2.24.4 o posterior y Docker iniciado. No requiere instalar Node para ejecutar la interfaz en Docker. Desde la raíz del repositorio, usar un único procedimiento para iniciar el sistema completo:

```powershell
go run ./cmd/localup
```

El comando genera un .env privado con credenciales aleatorias si todavía no existe y ejecuta Docker Compose con compose.yaml, compose.frontend.yaml y compose.observability.yaml. Construye las aplicaciones, inicia PostgreSQL, MongoDB, Redis, RabbitMQ y Solr, los cuatro microservicios, las dos réplicas de Flota y su balanceador, el indexador, API Gateway, frontend, Prometheus, Grafana y Jaeger. Espera los healthchecks disponibles y muestra las direcciones publicadas. Un fallo devuelve un código de salida distinto de cero.

| Entrada | Dirección predeterminada |
| --- | --- |
| Aplicación web | [http://127.0.0.1:8081](http://127.0.0.1:8081) |
| API Gateway | [http://127.0.0.1:8080](http://127.0.0.1:8080) |
| Grafana | [http://127.0.0.1:3000](http://127.0.0.1:3000) |
| Prometheus | [http://127.0.0.1:9090](http://127.0.0.1:9090) |
| Jaeger | [http://127.0.0.1:16686](http://127.0.0.1:16686) |

Grafana usa el usuario admin y GRAFANA_ADMIN_PASSWORD del .env local. Se aprovisionan automáticamente la fuente Prometheus y el tablero «Car Cruds · Operación». Prometheus consulta los siete procesos instrumentados con el token interno, que no se entrega al navegador. Las bases y los componentes de soporte se publican solo en loopback.

| Observabilidad | Qué mostrar en la defensa |
| --- | --- |
| Grafana, tablero «Car Cruds · Operación» | Servicios respondiendo, latencia p95 y 5xx por servicio, caché y lecturas a MongoDB, breaker de Redis, historial y cola de fallidos, solicitudes y disponibilidad por réplica de Flota, alertas activas |
| Prometheus, [http://127.0.0.1:9090/alerts](http://127.0.0.1:9090/alerts) | Nueve reglas, con objetivos y umbrales en [D11](docs/adr/ADR-011-observabilidad.md); sin canal de notificación saliente |
| Jaeger | Traza de una reserva: gateway → Alquileres → Clientes y Flota. El balanceador propaga el contexto, pero no genera spans propios. El contexto no se propaga por RabbitMQ; los eventos se vinculan por `eventId` |
| Logs | JSON por contenedor (`docker compose logs <servicio>`), con `request_id`, instancia y `trace_id` |

En Azure solo Jaeger está en ejecución, accesible por túnel SSH. Prometheus y Grafana no están habilitados allí ([DESPLIEGUE](docs/DESPLIEGUE.md)).

Abrir el frontend, elegir Crear cuenta y registrarse en /registro. El alta inicia sesión como CUSTOMER; /iniciar-sesion permite volver a ingresar. Los roles ADMIN y EMPLOYEE usan la misma sesión para /operador. No existen contraseñas administrativas predeterminadas ni acceso público mediante tokens. La asignación administrativa inicial y la gestión posterior de roles se explican en [seguridad y autenticación](docs/SEGURIDAD-AUTENTICACION.md); la [guía del frontend](frontend/README.md) detalla los permisos.

localup reutiliza devsetup, que ya genera GRAFANA_ADMIN_PASSWORD, las claves JWT y las credenciales de infraestructura. Conserva un .env existente y no rota secretos ni borra datos. Un entorno anterior debe tener las variables requeridas de [.env.example](.env.example); las claves JWT faltantes se agregan con go run ./cmd/devsetup -add-jwt. No reemplazar credenciales de bases ya inicializadas.

**Variables de entorno.** `devsetup` genera todas las obligatorias; no hace falta escribirlas a mano. Los valores reales permanecen en `.env`, fuera de Git.

| Grupo | Variables | Obligatoria |
| --- | --- | --- |
| Credenciales de almacenes | `POSTGRES_PASSWORD`, `CUSTOMERS_DB_PASSWORD`, `RENTALS_DB_PASSWORD`, `EMPLOYEES_DB_PASSWORD`, `MONGO_ROOT_PASSWORD`, `MONGO_FLEET_PASSWORD`, `REDIS_PASSWORD`, `RABBITMQ_PASSWORD` | Sí |
| Identidad | `JWT_PUBLIC_KEY`; `JWT_SIGNING_SEED`, la clave privada, solo en Clientes; `AUTH_ADMIN_TOKEN`, `AUTH_CLIENT_TOKEN`, `AUTH_GYM_TOKEN`, `AUTH_SERVICE_TOKEN` para integraciones | Sí |
| Observabilidad | `GRAFANA_ADMIN_PASSWORD` | Sí, con `compose.observability.yaml` |
| Hospital | `CLINIC_BASE_URL` (terminada en `/v1`), `CLINIC_API_KEY`, `CLINIC_TIMEOUT` (2 s por defecto) | No; sin URL el envío queda deshabilitado |
| Ajustes | `APP_PORT`, `WEB_PORT`, `GRAFANA_PORT`, `PROMETHEUS_PORT`, `JAEGER_PORT`, `GATEWAY_MAX_IN_FLIGHT` (64), `JWT_ACCESS_TTL` (15 min), `CUSTOMER_SESSION_TTL` (12 h), `AUTH_GYM_TOKEN_EXPIRES_AT`, `HISTORY_RETRY_DELAYS` (por defecto 5 s a 5 min), `SEED_DEMO` | No |
| Solo VM pública | `PUBLIC_HOST` | Sí, con `compose.deploy.yaml` |

El proyecto predeterminado es car-cruds. Para una instancia existente conservar su nombre, archivos adicionales y puertos; por ejemplo, go run ./cmd/localup -project nombre-existente -override ruta/al/override.yaml. No cambiar de nombre de proyecto si se pretende reutilizar sus volúmenes. Se puede repetir -override para conservar varios archivos adicionales. Los puertos publicados en el .env se ajustan con APP_PORT, WEB_PORT, GRAFANA_PORT, PROMETHEUS_PORT y JAEGER_PORT; para los otros puertos se puede proporcionar un override. La reproducción aislada y los resultados están en [PUESTA-EN-MARCHA](docs/PUESTA-EN-MARCHA.md).

Para detener sin eliminar contenedores ni volúmenes, usar los mismos archivos y nombre de proyecto:

```powershell
docker compose -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml stop
```

Las integraciones Hospital y Gimnasio conservan sus contratos y configuración. El arranque local no crea conexiones externas ni inventa claves del Hospital. Sin proveedor configurado se pueden guardar intenciones locales, pero las operaciones que requieren al proveedor permanecen pendientes.

La verificación opcional go run ./cmd/smoke -history recorre el backend local con fixtures propios y no llama a proveedores externos. Su [guía](cmd/smoke/README.md) explica las variables para puertos personalizados. No es necesaria para utilizar la aplicación.

## Documentación de endpoints y Swagger

La [referencia completa de API](docs/API.md) explica las operaciones HTTP implementadas (53 en el inventario que valida `scripts/check-api-docs.py` en CI), sus permisos, entradas, respuestas, errores y flujos. Para abrir Swagger UI sin bases de datos ni credenciales:

```powershell
go run ./cmd/apidocs
```

Abrir [http://127.0.0.1:8090/api/](http://127.0.0.1:8090/api/). El menú reúne Clientes, Flota, Alquileres, Empleados/gimnasio, integración clínica y rutas técnicas. Incluye recursos locales y funciona sin conexión una vez disponible el código. Es un visor de lectura; los ejemplos se ejecutan por el gateway con el rol correspondiente. No reemplaza la interfaz de negocio ni acredita aceptación externa. En Azure, el contrato de Empleados se publica en <https://57-156-56-201.sslip.io/contracts/employees-openapi.json>. [Contratos y ejemplos](docs/contracts/README.md).

## Pruebas y automatización

```powershell
go test -race -count=1 -v ./cmd/... ./internal/... ./services/...
go vet ./cmd/... ./internal/... ./services/...
go -C mocks/rentals test -race -count=1 ./...
# Cobertura de servicios e internal (66,4 % el 07/12/2026 con dependencias reales)
go test -count=1 -covermode=atomic -coverpkg=./services/...,./internal/... -coverprofile=cover.out ./services/... ./internal/... ./integration/... ./cmd/gateway/...
```

Las pruebas de integración requieren variables `TEST_*` explícitas y dependencias reales, descritas en los README de cada servicio. Sin ellas, los casos correspondientes se omiten; una omisión no demuestra persistencia ni integración. Como antecedente, el 14 de octubre la suite final de componentes sobre el backend corregido aprobó 60 pruebas con todas las dependencias configuradas, sin omisiones; vet y el nuevo recorrido de 78 solicitudes también finalizaron satisfactoriamente.

El [workflow del backend](.github/workflows/ci.yml) tiene tres trabajos. El primero valida contratos OpenAPI, ejemplos y cobertura de rutas. El segundo ejecuta pruebas con detector de carreras y análisis estático. El tercero levanta Docker Compose y ejecuta las pruebas con dependencias reales, la medición de caché y frescura de búsqueda, `cmd/smoke -history`, `checkshared` y el contrato con el código original del hospital. El [workflow del frontend](.github/workflows/frontend.yml) ejecuta pruebas y build. Sobre `309a443` aprobaron los cuatro trabajos el 11 de noviembre de 2026 ([backend](https://github.com/Gerpeirone/Car-Cruds/actions/runs/43055829684), [frontend](https://github.com/Gerpeirone/Car-Cruds/actions/runs/43055829457)). La CI usa MongoDB 7.0 por el kernel del runner ([ARCHITECTURE §9](docs/ARCHITECTURE.md#9-limitaciones-conocidas-y-deuda-técnica-aceptada)).

El despliegue en Azure, su verificación y los procedimientos de actualización se describen en [DESPLIEGUE](docs/DESPLIEGUE.md).

La [revisión de cierre de E2 del 15 de octubre](docs/REVISION-E2-2026-10-15.md) registra las correcciones de despliegue y de retención de conexiones en reservas. `go run ./cmd/checkshared -url http://127.0.0.1:8080 -env .env` verifica por lecturas la autenticación, proyección mínima, paginación y permisos de la capacidad compartida. Para una URL externa exige HTTPS y un destino explícito; no sigue redirecciones ni acredita aceptación del gimnasio.

Las herramientas opcionales `go run ./cmd/messagecheck` y `pwsh -File ./scripts/verify-resilience.ps1` verifican cola de fallidos y recuperación de componentes propios. Para otro proyecto Compose: `-project <nombre>` en `messagecheck`, `-ProjectName`/`-EnvFile` en los `.ps1` y `CARCRUDS_PROJECT=<nombre>` en los `.sh`; los puertos y credenciales se toman de ese proyecto y no se modifica ningún servicio si no está en ejecución. `go run ./cmd/historyreplay` inspecciona y reprocesa el historial apartado en la cola de fallidos ([procedimiento](cmd/historyreplay/README.md)). `go run ./cmd/load` realiza carga GET local; `pwsh -File ./scripts/measure-cache.ps1 -DurationSeconds 5` compara caché caliente y fallback, restaurando Redis. Sus resultados y condiciones están en [EVIDENCIA-E2](docs/EVIDENCIA-E2.md).

## Servicios y propiedad de datos

| Servicio | Responsabilidad | Guía |
| --- | --- | --- |
| Clientes | Perfil y habilitación de conductor; historial de alquileres completados | [README](services/customers/README.md) |
| Flota | Características, tarifa vigente y proyecciones de lectura | [README](services/fleet/README.md) |
| Alquileres | Disponibilidad temporal, agenda y ciclo de vida | [README](services/rentals/README.md) |
| Empleados | Empleados, membresías y seguimiento administrativo de turnos | [README](services/employees/README.md) |

Consultar disponibilidad no bloquea un auto. Reservar vuelve a validar las fechas y el precio autoritativo; repetir la misma clave y solicitud recupera el resultado persistido. Redis y Solr no autorizan la tarifa de confirmación ni la agenda.

`GET /v1/employees` devuelve únicamente `employeeId` y `displayName` de empleados activos. El ID es estable y no se reasigna a otra persona. Gimnasio vincula manualmente al socio, completa DNI/email de su lado y envía evidencia a `POST /v1/employees/membership-evidence`. Puede verificar bajas mediante `GET /v1/employees/{id}/status`, que devuelve solo ID y estado laboral y no cancela membresías. No puede administrar empleados ni consultar informes internos.

El [contrato implementado](docs/contracts/employees-openapi.json), versión 0.5.0, suma historial administrativo y conserva lista, estado y evidencia para Gimnasio. [COMUNICACION-GIMNASIO](docs/COMUNICACION-GIMNASIO.md) explica direcciones, cuerpo, correcciones, informe y trabajo pendiente del equipo de Pablo; [ACUERDO-GIMNASIO](docs/ACUERDO-GIMNASIO.md) responde sus preguntas y propone el perfil mensual: ingresos efectivos, pagos del mes y costo neto por meses iguales. Meses parciales quedan en `null` hasta acordar su tratamiento. Se aceptan fotografías provisionales y correcciones históricas. En Azure, el contrato 0.5.0 se publica en JSON y las consultas del Gimnasio responden. La confirmación semántica del perfil mensual y la evidencia de aceptación desde el backend del Gimnasio siguen pendientes.

## Documentación

Para presentar y reproducir el sistema, consultar [Arquitectura](docs/ARCHITECTURE.md), [operación en Azure](docs/DESPLIEGUE.md), [matriz del enunciado](docs/ENTREGA-3.md#trazabilidad-del-enunciado) y [guion de defensa](docs/GUION-PRESENTACION.md).

| Archivo | Contenido |
| --- | --- |
| [Enunciado TP Final.md](Enunciado%20TP%20Final.md) y [clases.zip](clases.zip) | Requisitos y material de cátedra |
| [SPEC.md](SPEC.md) | Alcance, reglas RN-01 a RN-22 y estados |
| [BACKLOG.md](docs/BACKLOG.md) | 9 épicas; identificadores HU-01 a HU-28 conservados, HU-10 retirada |
| [REQUERIMIENTOS.md](docs/REQUERIMIENTOS.md) | Identificadores RF-01 a RF-22 y 12 RNF; RF-10 retirado |
| [ARCHITECTURE.md](docs/ARCHITECTURE.md) | Servicios, estilos, datos y comunicaciones |
| [Índice ADR](docs/adr/README.md) | D1 a D13, decisiones vigentes (ADR-024 para D9), reemplazadas y retiradas |
| [ESTADO-IMPLEMENTACION.md](docs/ESTADO-IMPLEMENTACION.md) | Código disponible, pruebas y límites de la evidencia |
| [EVIDENCIA-E2.md](docs/EVIDENCIA-E2.md) y [POSTMORTEM.md](docs/POSTMORTEM.md) | Informes, reproducción y fallas controladas |
| [CUMPLIMIENTO-ENUNCIADO.md](docs/CUMPLIMIENTO-ENUNCIADO.md) y [GUIA-DEFENSA.md](docs/GUIA-DEFENSA.md) | Matriz final contra el enunciado oficial (07/12/2026) y procedimiento reproducible de la defensa individual |
| [AUDITORIA-FINAL.md](docs/AUDITORIA-FINAL.md) | Auditoría técnica final, correcciones y mediciones del 07/12/2026 |
| [ENTREGA-3.md](docs/ENTREGA-3.md) y [GUION-PRESENTACION.md](docs/GUION-PRESENTACION.md) | Matriz del enunciado para la presentación grupal y guion de defensa |
| [DESPLIEGUE.md](docs/DESPLIEGUE.md) | Despliegue en Azure, verificación, actualización y vuelta atrás |
| [ENTREGA-2.md](docs/ENTREGA-2.md) | Matriz de cumplimiento para el 23 de octubre |
| [INTEGRACIONES.md](docs/INTEGRACIONES.md) | Acuerdos externos EXT-01 a EXT-16 |
| [Contratos](docs/contracts/README.md) | API propias actuales y artefactos históricos |
| [Referencia de endpoints y Swagger](docs/API.md) | Operaciones HTTP: permisos, entradas, respuestas, errores, ejemplos y visor local |
| [ENTREGA-1.md](docs/ENTREGA-1.md) | Evidencia histórica de la primera entrega |

## Organización

```text
cmd/             Ejecutables, preparación local y verificaciones
internal/        Autenticación, HTTP, observabilidad y configuración compartida
services/        Clientes, Flota, Alquileres y Empleados
gateway/         Documentación del gateway implementado
load-balancer/   Configuración NGINX y documentación
infra/           Configuración de infraestructura e imágenes
frontend/        Interfaz React del cliente, del operador y de personal
mocks/rentals/   Mock histórico de la entrega 1
docs/            Especificación, ADR, contratos y evidencia
```

Los cambios se presentan en ramas de trabajo y mediante pull request. Su integración en `main` requiere aprobación del equipo. Los archivos de entorno, temporales, ejecutables y logs permanecen fuera de Git.

## Integraciones externas

**Pendiente:** aceptación desde el backend del Gimnasio, aceptación formal del Hospital, ensayo conjunto de caída del proveedor, pacientes reales y condiciones económicas.

El informe propio `GET /v1/employees/reports/memberships?period=2026-10` distingue afiliación, uso, costo por membresía, gastos por empleado y totales por período/moneda; solo administración y servicio pueden consultarlo. Una respuesta faltante no significa “no uso” ni costo cero.

La [comunicación con el hospital de Octi](docs/COMUNICACION-HOSPITAL.md) mantiene vínculo, intención durable, solicitud y consulta por el contrato oficial Turnos para socios 1.0.0 fijado a `c0b65f4`. `GET /v1/employees/reports/clinic` muestra la última intención por empleado. Configurar `CLINIC_BASE_URL` terminada en `/v1` y `CLINIC_API_KEY` fuera de Git; sin URL el envío permanece deshabilitado. Un timeout conserva estado desconocido y permite recuperación explícita con la misma clave/datos, tras la espera durable. Solicitudes antiguas enviadas sin procedencia idempotente nunca se reenvían como POST. Empleados también lee el catálogo de médicos y la facturación del hospital (`GET /v1/employees/clinic/doctors` y `/usage`). Trata `422 OUTSIDE_SCHEDULE` como rechazo definitivo ([ADR-024](docs/adr/ADR-024-consumo-turnos-ampliado.md)). La prueba de contrato (`integration/cliniccontract`) se ejecuta en CI contra el código del proveedor fijado en `c0b65f4`. En Azure la integración está configurada y sus consultas se verificaron. Pacientes reales, condiciones económicas y aceptación formal siguen pendientes.

Estas funciones corresponden a RN-15 a RN-22, RF-13 a RF-17/RF-19 y HU-13 a HU-17/HU-23. No se han implementado endpoints de otros grupos ni se han asignado tarifas o resultados médicos. La lista propia y los puertos permiten avanzar sin presentar acuerdos inexistentes.

## Autenticación y sesiones

El registro inicia una sesión real con JWT Ed25519 de 15 minutos y refresh rotativo en PostgreSQL. Gateway y servicios verifican la identidad. El alta de vehículos exige rol autorizado y patente única en MongoDB. Consultar el flujo, las variables, la compatibilidad y el guion de defensa en [Seguridad y autenticación](docs/SEGURIDAD-AUTENTICACION.md).
