# Documento de arquitectura — Car Cruds

> **Estado al 07/12/2026:** este documento describe la rama `feature/auth-security-improvements` en `f737cec` y posteriores. Esa revisión incorpora la autenticación JWT, la retirada de licencias ([ADR-023](adr/ADR-023-retirada-licencias.md)), la serialización de la agenda por vehículo ([D4](adr/ADR-004-consistencia-concurrencia.md)), los reintentos diferidos del historial con reproceso ([D5](adr/ADR-016-comunicacion-v2.md)) y nueve alertas ([D11](adr/ADR-011-observabilidad.md)). Azure sigue ejecutando `309a443`; su actualización está preparada y no ejecutada ([DESPLIEGUE §6.J](DESPLIEGUE.md#j-actualizar-la-vm-a-la-revisión-final-de-la-rama-featureauth-security-improvements-preparado-no-ejecutado)). El cumplimiento requisito por requisito está en [CUMPLIMIENTO-ENUNCIADO](CUMPLIMIENTO-ENUNCIADO.md).

> **Cierre de la entrega 3 — 11/11/2026:** `main` `309a443` está desplegado en Azure (`https://57-156-56-201.sslip.io`) con CI aprobada. Caddy publica la interfaz, la API y el contrato de Empleados 0.5.0. El balanceador de Flota resuelve sus réplicas por DNS ([D12](adr/ADR-012-balanceo-carga.md)). Lo verificado en Azure y lo probado en CI o laboratorio se distingue en [DESPLIEGUE](DESPLIEGUE.md#verificación-en-azure-del-11112026). Los avisos del 8 y 9 de noviembre se conservan en [ENTREGA-3](ENTREGA-3.md) y en el historial de Git.

**Alcance vigente — 23/10/2026:** [ADR-018](adr/ADR-018-empleados-sin-candidatos.md) sustituye D1/D3 en el alcance de personal: Empleados se limita a personal registrado, membresías y seguimiento administrativo de turnos; las tablas, migraciones y referencias históricas se conservan sin acceso activo. Los cuatro servicios y sus tecnologías se mantienen. Nuevos vínculos, intenciones y primer envío de turnos requieren empleado activo; historia y actualización de evidencia previa de inactivos continúan disponibles. Las evidencias fechadas corresponden a sus revisiones.

| Campo | Valor |
| --- | --- |
| Versión documental | 0.8 |
| Fecha | 9 de diciembre de 2026 |
| Estado | Backend, frontend y entrada pública desplegados en Azure (`main` `309a443`); aceptación desde el backend de Gimnasio pendiente |
| Hito | Presentación grupal — 11 o 13 de noviembre de 2026 |
| Decisiones | D1–D13, con historial de reemplazos en [el índice ADR](adr/README.md) |

## 1. Propósito y alcance operativo

Car Cruds administra alquileres por período y tarifa. Alquileres conserva precio y agenda; retiro/devolución controlan la ocupación física. Empleados administra empleados, membresías y seguimiento administrativo de turnos. El gimnasio consume su lista y aporta membresías/gastos; el hospital de Octi provee Turnos para socios 1.0.0. [ADR-019](adr/ADR-019-consumo-turnos-socios.md) adapta el flujo existente a ese contrato. La aceptación formal de ambos grupos sigue pendiente.

Los cuatro servicios propios, gateway, NGINX, persistencia, mensajería, índice y caché se ejecutan con Docker Compose en local y en Azure. La lista de empleados funciona por API propia; la interfaz incluye alquiler, registro y sesión de clientes, Mis alquileres, Personal, Hospital y Gimnasio. La evidencia de aceptación desde el backend de Gimnasio sigue pendiente. [ESTADO-IMPLEMENTACION](ESTADO-IMPLEMENTACION.md) contiene la evidencia del recorrido, pruebas, reinicio y traza.

## 2. Contexto — C4, nivel 1

```mermaid
flowchart TB
    Client["Cliente<br/>Busca y reserva"]
    Operator["Operador<br/>Gestiona alquileres"]
    Personnel["Responsable de personal<br/>Gestiona empleados"]
    System["Car Cruds<br/>Alquiler de autos y personal"]
    Gym["Gimnasio de Pablo<br/>Sistema consumidor"]
    Clinic["Hospital de Octi<br/>Sistema proveedor"]

    Client -->|"React por HTTPS"| System
    Operator -->|"Catálogo y alquileres"| System
    Personnel -->|"Administración propia"| System
    Gym -->|"Consulta personal y envía evidencia"| System
    System -->|"Consume Turnos para socios"| Clinic

    classDef person fill:#16324f,color:#fff,stroke:#16324f;
    classDef system fill:#2f80ed,color:#fff,stroke:#2f80ed;
    classDef external fill:#888,color:#fff,stroke:#606060;
    class Client,Operator,Personnel person;
    class System system;
    class Gym,Clinic external;
```

**Figura 1. Contexto del sistema.** Las flechas indican quién inicia cada interacción. El estado de aceptación se registra en la matriz de Entrega 3. Una persona registrada como empleado no adquiere por ello habilitación de conductor. Los informes no infieren diagnóstico, aptitud ni contratación.

## 3. Contenedores — C4, nivel 2

```mermaid
flowchart TB
    User["Navegador y aplicaciones autorizadas"]
    Gym["Gimnasio<br/>Aceptación pendiente"]
    Clinic["Hospital<br/>Turnos para socios 1.0.0"]
    subgraph System["Car Cruds"]
        Edge["Caddy<br/>HTTPS público"]
        Web["Frontend web<br/>React · NGINX"]
        GW["Gateway Go<br/>Autenticación y proxy"]
        Customers["Clientes · Go<br/>Capas"]
        Rentals["Alquileres · Go<br/>Hexagonal"]
        Employees["Empleados · Go<br/>Hexagonal"]
        LB["NGINX interno<br/>Round-robin y DNS dinámico"]
        subgraph Replicas["Flota · Go · Capas"]
            A["Flota A"]
            B["Flota B"]
        end
        CDB[("PostgreSQL Clientes")]
        RDB[("PostgreSQL Alquileres")]
        EDB[("PostgreSQL Empleados")]
        FDB[("MongoDB Flota")]

        Edge -->|"/v1/*"| GW
        Edge -->|"Interfaz"| Web
        Web -.->|"Proxy local /v1/*"| GW
        GW --> Customers
        GW --> Rentals
        GW --> Employees
        GW --> LB
        Rentals -->|"Conductor"| Customers
        Rentals -->|"Tarifa autoritativa"| LB
        LB --> A
        LB --> B
        Customers --> CDB
        Rentals --> RDB
        Employees --> EDB
        A --> FDB
        B --> FDB
    end
    User -->|"HTTPS con Bearer"| Edge
    Gym -->|"HTTPS y Bearer gym"| Edge
    Employees -->|"HTTPS y X-API-Key"| Clinic
    classDef app fill:#2f80ed,color:#fff,stroke:#2f80ed;
    classDef data fill:#27ae60,color:#fff,stroke:#207c48;
    classDef support fill:#c98b2b,color:#fff,stroke:#91631e;
    classDef pending fill:#eee,color:#333,stroke:#888,stroke-dasharray:5 5;
    class GW,Customers,Rentals,Employees,A,B app;
    class CDB,RDB,EDB,FDB data;
    class LB,Edge,Web support;
    classDef external fill:#888,color:#fff,stroke:#606060;
    class Clinic external;
    class Gym pending;
```

**Figura 2. Servicios y fuentes operativas.** Flota A/B son réplicas del mismo servicio; hay cuatro servicios de negocio. El borde discontinuo indica la aceptación externa pendiente. El gateway y Alquileres utilizan el mismo balanceador. Empleados llama al Hospital directamente desde su adaptador.

En local, gateway y web se publican únicamente en loopback. En la VM de Azure, Caddy es la única entrada pública (80/443): termina HTTPS, responde 404 en `/internal/*`, envía `/v1/*` al gateway, sirve el OpenAPI en la ruta exacta del Caddyfile y deriva la interfaz a NGINX. Las llamadas internas son HTTP/JSON autenticadas. Cada base PostgreSQL tiene nombre y credenciales propios dentro del servidor local; no hay JOIN ni claves foráneas entre servicios.

```mermaid
flowchart TB
    subgraph System["Car Cruds · estructuras derivadas"]
        Fleet["Flota A/B<br/>MongoDB como fuente"]
        Rentals["Alquileres<br/>Finaliza alquiler"]
        Customers["Clientes<br/>Historial"]
        Broker["RabbitMQ<br/>Entrega al menos una vez"]
        Indexer["Indexador Go<br/>Versión y CAS"]
        Search[("Solr · índice")]
        Cache[("Redis · fichas")]
        Rentals -.->|"RentalCompleted.v1 / outbox"| Broker
        Fleet -.->|"VehicleChanged.v1 / outbox"| Broker
        Broker -.->|"ACK tras efecto durable"| Customers
        Broker -.-> Indexer
        Indexer -->|"Fuente vigente + actualización condicional"| Search
        Fleet -->|"Búsqueda"| Search
        Fleet -->|"Cache-aside versionado"| Cache
    end
    classDef app fill:#2f80ed,color:#fff,stroke:#2f80ed;
    classDef data fill:#27ae60,color:#fff,stroke:#207c48;
    classDef support fill:#c98b2b,color:#fff,stroke:#91631e;
    class Fleet,Rentals,Customers,Indexer app;
    class Search,Cache data;
    class Broker support;
```

**Figura 3. Mensajería y lecturas derivadas.** La línea discontinua indica evento interno; no significa componente pendiente en esta figura. El indexador es un componente de Flota. Las integraciones externas usan HTTP. RabbitMQ distribuye eventos internos.

```mermaid
flowchart TB
    subgraph Local["Local · cmd/localup · compose.yaml + compose.frontend.yaml + compose.observability.yaml"]
        LDev["Navegador del desarrollador"]
        LWeb["NGINX web<br/>127.0.0.1:8081"]
        LGW["Gateway<br/>127.0.0.1:8080"]
        LApp["Clientes · Alquileres · Empleados<br/>LB NGINX · Flota A/B · indexador"]
        LData[("PostgreSQL · MongoDB · Redis<br/>RabbitMQ · Solr<br/>solo loopback")]
        LJaeger["Jaeger<br/>127.0.0.1:16686"]
        LProm["Prometheus<br/>127.0.0.1:9090 · 9 alertas"]
        LGraf["Grafana<br/>127.0.0.1:3000"]
        LDev --> LWeb
        LDev --> LGW
        LWeb -->|"/v1/*"| LGW
        LGW --> LApp
        LApp --> LData
        LApp -.->|"OTLP HTTP"| LJaeger
        LGW -.->|"OTLP HTTP"| LJaeger
        LProm -.->|"/internal/metrics cada 5 s<br/>7 procesos, token de servicio"| LApp
        LProm -.-> LGW
        LGraf -.->|"Consulta"| LProm
    end
    subgraph Azure["Azure · VM vm-carcruds · compose.yaml + compose.deploy.yaml"]
        Internet["Internet"]
        Caddy["Caddy<br/>80/443 · única entrada pública"]
        AWeb["NGINX web<br/>sin puerto publicado"]
        AGW["Gateway"]
        AApp["Clientes · Alquileres · Empleados<br/>LB NGINX · Flota A/B · indexador"]
        AData[("PostgreSQL · MongoDB · Redis<br/>RabbitMQ · Solr<br/>solo loopback")]
        AJaeger["Jaeger<br/>loopback, por túnel SSH"]
        Contract["Contrato de Empleados<br/>/contracts/employees-openapi.json"]
        Internet -->|"HTTPS"| Caddy
        Caddy -->|"/v1/*"| AGW
        Caddy -->|"Interfaz"| AWeb
        Caddy --- Contract
        AGW --> AApp
        AApp --> AData
        AApp -.->|"OTLP HTTP"| AJaeger
        AGW -.->|"OTLP HTTP"| AJaeger
    end
    Hospital["Hospital · Turnos para socios"]
    AApp -->|"Empleados · HTTPS · X-API-Key"| Hospital
    classDef app fill:#2f80ed,color:#fff,stroke:#2f80ed;
    classDef data fill:#27ae60,color:#fff,stroke:#207c48;
    classDef support fill:#c98b2b,color:#fff,stroke:#91631e;
    classDef obs fill:#8e44ad,color:#fff,stroke:#6c3483;
    classDef external fill:#888,color:#fff,stroke:#606060;
    class LGW,LApp,AGW,AApp app;
    class LData,AData data;
    class LWeb,AWeb,Caddy,Contract support;
    class LJaeger,LProm,LGraf,AJaeger obs;
    class Hospital external;
```

**Figura 4. Distribución de componentes por entorno.** En local, `cmd/localup` combina tres archivos Compose. Publica interfaz, gateway, Jaeger, Prometheus y Grafana solo en `127.0.0.1`; no usa Caddy. En Azure, la VM combina `compose.yaml` y `compose.deploy.yaml`. Caddy es la única entrada pública: responde 404 en `/internal/*`, sirve el contrato de Empleados, envía `/v1/*` al gateway y el resto a la interfaz. Jaeger forma parte de `compose.yaml` y también se ejecuta en la VM, accesible solo por túnel SSH ([DESPLIEGUE](DESPLIEGUE.md)). Prometheus y Grafana **no** están habilitados en Azure: requieren agregar `compose.observability.yaml` ([D11](adr/ADR-011-observabilidad.md)). Las líneas punteadas son telemetría. El Hospital se consume desde Empleados; en local, sin `CLINIC_BASE_URL`, el envío permanece deshabilitado.

### Propiedad de datos

| Servicio | Datos propios | Garantía principal |
| --- | --- | --- |
| Clientes | Perfil y estado, inbox e historial | Habilitación e historial deduplicado |
| Flota | Ficha, tarifa, versión y eventos pendientes | Documento/outbox atómicos |
| Alquileres | Agenda, reserva, precio, idempotencia y outbox | Exclusión de períodos y un alquiler activo por auto |
| Empleados | Empleados, membresías, vínculos de pacientes, intenciones y evidencia de turnos | Baja lógica, lista mínima y trazabilidad |

**Alquileres es la única autoridad sobre disponibilidad temporal.** Flota no duplica esa verdad con un booleano. Solr y Redis no autorizan el precio de confirmación. Un cambio de tarifa no modifica una reserva ya confirmada.

## 4. Arquitectura interna y tecnologías

### Responsabilidades, contratos y operación

Los ejecutables en `cmd/` comparten Go y `net/http`. Las aplicaciones HTTP escuchan en 8080 dentro de Compose. El balanceador de Flota escucha en 80 dentro de la red. Los roles y códigos por operación están en [API.md](API.md). Los endpoints de diagnóstico se protegen con Bearer `admin` o `service`.

| Servicio | Operaciones y entidades | Validaciones, permisos y dependencias | Verificación |
| --- | --- | --- | --- |
| Clientes | `/v1/customers`, `/v1/customers/{id}`. Cliente, estado, inbox e historial. | La capa de negocio valida el identificador, nombre y estado del cliente. El adaptador HTTP verifica rol y ámbito de cliente. PostgreSQL conserva perfiles e historial. RabbitMQ entrega el evento de devolución. | [Unitarios](../services/customers/business/service_test.go) y [persistencia e inbox](../services/customers/data/postgres_integration_test.go). |
| Flota | `/v1/vehicles`, `/v1/vehicles/search`, ficha, tarifa y reindexación. Vehículo con versión y eventos embebidos. | Escrituras de operador validan ficha, moneda, tarifa y versión. MongoDB es fuente. Redis acelera fichas. Solr permite búsqueda y RabbitMQ alimenta el indexador. Cuando falla el índice, la búsqueda informa indisponibilidad. | [Pruebas de MongoDB](../services/fleet/mongo_integration_test.go), [Solr](../services/fleet/solr_integration_test.go) y [Redis](../services/fleet/redis_eviction_integration_test.go). |
| Alquileres | `/v1/reservations`, `/v1/availability`, retiro, devolución y mantenimiento. Reserva, agenda e idempotencia. | Valida fechas, estado activo del cliente, importe esperado y transiciones. Cliente limitado a sus reservas y operador a acciones autorizadas. Consulta Clientes y Flota con credencial interna. PostgreSQL excluye solapamientos y confirma devolución y outbox juntos. | [Pruebas del núcleo](../services/rentals/application/service_test.go) y [concurrencia en PostgreSQL](../services/rentals/adapters/postgres/repository_integration_test.go). |
| Empleados | `/v1/employees`, administración, membresías y `/v1/employees/clinic/*`. Empleado, fotografía mensual, vínculo e intención de turno. | Valida empleado activo para nuevas acciones clínicas, versiones de evidencia y permisos por rol. PostgreSQL es la fuente local. El adaptador usa `X-API-Key` al consultar el Hospital. Conserva incertidumbre ante respuestas técnicas. | [Contrato de Gimnasio sobre PostgreSQL](../services/employees/adapters/postgres/gym_http_test.go), [adaptador Hospital](../services/employees/adapters/clinic/client_test.go) y [contrato del proveedor](../integration/cliniccontract/contract_test.go). |

### Seguridad y diagnóstico de una solicitud

La credencial de aplicación es un Bearer opaco. El gateway autentica, aplica admisión y reenvía la solicitud. Los servicios vuelven a autenticar y limitan las operaciones por rol. Los tokens `admin`, `client`, `gym` y `service` son distintos. `gym` puede tener un vencimiento RFC3339. La clave del Hospital reside en Empleados. Las credenciales y los respaldos del entorno quedan fuera de Git. La autorización de operador era por aplicación y no identificaba individualmente a cada persona. 07/12: las personas usan cuentas con JWT Ed25519 y roles `client`, `employee` y `admin`; los Bearer opacos se conservan para integraciones, como `gym` y `service` ([ADR-022](adr/ADR-022-autenticacion-jwt.md), sección [Identidad y autorización](#identidad-y-autorización)). [Middleware](../internal/platform/http.go) · [Gateway](../cmd/gateway/main.go) · [Operación segura](DESPLIEGUE.md#4-credenciales)

```mermaid
sequenceDiagram
    participant B as Navegador React
    participant C as Caddy HTTPS
    participant N as NGINX web
    participant G as Gateway
    participant E as Empleados
    participant P as PostgreSQL
    B->>C: GET /operador/gimnasio
    C->>N: Sirve SPA y assets
    N-->>B: HTML y JavaScript
    B->>C: GET /v1/admin/employees con Bearer
    C->>G: Proxy /v1/*
    G->>E: Reenvía credencial y X-Request-ID
    E->>P: Consulta autorizada
    P-->>E: Resultados
    E-->>B: Respuesta por gateway y Caddy
```

En el despliegue de referencia Caddy reenvía la API directamente al gateway. En la variante local, NGINX web también puede derivar `/v1/*` al gateway para mantener el mismo origen del navegador. El runtime registra ruta, estado, duración, request ID y trace ID. Para comprobarlo, correlacionar el encabezado de respuesta con los logs JSON y con la traza de Jaeger. Prometheus y Grafana requieren su superposición de Compose y comprobación de operación. [ADR de observabilidad](adr/ADR-011-observabilidad.md) · [Traza de laboratorio](evidence/trace-reservation-2026-11-08.json)

### Persistencia operativa

```mermaid
flowchart LR
    C[Clientes] --> CP[(PostgreSQL customers)]
    R[Alquileres] --> RP[(PostgreSQL rentals)]
    E[Empleados] --> EP[(PostgreSQL employees)]
    F[Flota] --> M[(MongoDB fleet.vehicles)]
    M --> O[Outbox embebido]
    CP --- CI[Perfil, inbox e historial]
    RP --- RI[Reserva, agenda, idempotencia y outbox]
    EP --- EI[Empleados, membresías, vínculos e intenciones]
```

Un servidor PostgreSQL aloja tres bases con credenciales separadas. Las relaciones y transacciones de un servicio permanecen en su propia base. Empleados conserva la evidencia vigente en `membership_evidence`, su historia en `membership_evidence_history`, el vínculo en `clinic_patient_links` y el seguimiento en `clinic_review_requests` y `clinic_appointment_history`. El Hospital conserva su propia agenda y facturación. Flota escribe vehículo y outbox en un documento de MongoDB. Redis y Solr son estructuras derivadas. Compose monta volúmenes para los datos autoritativos. Las migraciones, verificaciones de persistencia y procedimiento de respaldo están enlazados en [D3](adr/ADR-015-persistencia-v2.md) y [Despliegue](DESPLIEGUE.md#6-actualizar-la-vm-de-azure).

| Servicio | Estilo implementado | Separación |
| --- | --- | --- |
| Clientes | Capas | Presentación HTTP → negocio → datos PostgreSQL |
| Flota | Capas | HTTP → servicio → repositorios MongoDB/Solr y caché |
| Alquileres | Hexagonal | Dominio/aplicación → puertos → adaptadores HTTP, PostgreSQL y mensajería |
| Empleados | Hexagonal | Dominio/aplicación → puertos → adaptadores HTTP/PostgreSQL y cliente del contrato Turnos para socios |

El núcleo hexagonal no depende de HTTP, SQL ni SDK de infraestructura. Repository, Adapter e inyección por constructores aíslan cambios y permiten unitarios con falsos. Outbox y consumidor idempotente protegen efectos derivados; cache-aside optimiza exploración. Flota usa un circuit breaker para acotar esperas ante fallas de Redis.

Los ejecutables están en `cmd/` y utilizan Go 1.26.1/`net/http`. La infraestructura real se define en `compose.yaml`; imágenes fijadas por digest y credenciales generadas fuera de Git. No se propone Event Sourcing, CQRS completo ni programación reactiva sin necesidad adicional.

## 5. Reserva y consistencia

1. Gateway autentica; Alquileres autoriza el ámbito del cliente.
2. Se resuelve la clave idempotente por aplicación/operación antes de volver a validar: misma intención recupera la respuesta original, una distinta produce conflicto.
3. Se consulta conductor a Clientes y tarifa vigente a Flota por el LB, omitiendo Redis/Solr.
4. Se validan fechas, duración, estado activo del cliente e importe esperado.
5. Una transacción PostgreSQL registra agenda exclusiva, reserva, precio congelado y respuesta idempotente.
6. Al devolver, otra transacción registra `COMPLETED` y `RentalCompleted` en outbox. El publicador confirma entrega antes de marcarlo publicado; Clientes registra inbox/historial antes del ACK.

La reserva no emite un evento sin consumidor definido. Los precios y la habilitación se leen antes de la transacción; esa ventana se acepta congelando la tarifa leída y revalidando conductor al retirar. No existe una transacción global entre servicios.

La revisión del 15 de octubre alinea la implementación con esa separación: lectura breve de idempotencia, validación HTTP sin retener conexión y transacción corta con segunda lectura bajo bloqueo. Solicitudes simultáneas pueden repetir lecturas externas, pero solo una respuesta por clave se confirma. La preparación cloud incorpora reinicio automático de servicios permanentes; el acceso público funciona en Azure desde la entrega 3. Ver [revisión de E2](REVISION-E2-2026-10-15.md).

[D4](adr/ADR-004-consistencia-concurrencia.md) utiliza exclusión de rangos, índice único parcial de alquiler activo y transiciones condicionales. La suite y el recorrido sobre PostgreSQL verificaron una sola ganadora concurrente, repetición y persistencia. El alquiler activo impide otro retiro aunque haya vencido su fin previsto.

## 6. Personal e integraciones

La lista propia activa devuelve únicamente `employeeId` y `displayName`. Conteo e ítems de una página utilizan READ ONLY REPEATABLE READ; el orden es estable. No hay instantánea entre páginas, ni debe inferirse una baja a partir de un recorrido incompleto. El gimnasio consulta la lista mínima y envía evidencia de membresías; no administra empleados ni accede a datos médicos.

Los informes externos deben distinguir afiliación, uso, gastos y evidencia faltante. El hospital deberá permitir identificar necesidad de consulta, solicitar turnos y conciliar cancelaciones/reprogramaciones. Se conservarán referencias y estados sin interpretar un timeout como “sin turno”. Tarifas, períodos, identidad y protocolos están pendientes en [INTEGRACIONES](INTEGRACIONES.md). 07/12: los protocolos de ambas integraciones están definidos por contratos HTTP ([contratos](contracts/README.md)). Siguen pendientes la confirmación semántica del perfil mensual del gimnasio, el tratamiento de meses parciales, los pacientes reales, las condiciones económicas y la aceptación formal.

El flujo clínico conserva vínculo explícito con paciente, intención durable, solicitud, consulta e informe. [ADR-019](adr/ADR-019-consumo-turnos-socios.md) adapta POST/GET a `/v1` con clave privada de consumidor e idempotencia. Antes de la red se guardan contrato, clave estable igual a `requestId` y espera durable. Cada acción explícita realiza como máximo un intento HTTP; no hay reintentos automáticos. Los recuperables reutilizan clave/datos al vencer `nextAttemptAt`; 429 respeta `Retry-After`. El vínculo, la intención y cada POST que pueda crear comprueban empleado activo en la transacción local. Una baja permite consulta y `refresh` de evidencia anterior sin cancelar. Las intenciones antiguas enviadas sin procedencia idempotente jamás se reenvían; su lectura exige pertenencia verificable al consumidor. `personKind` conserva únicamente `employee`. [COMUNICACION-HOSPITAL](COMUNICACION-HOSPITAL.md) detalla incertidumbre, errores operativos e historia. La versión actual muestra catálogo y cargos consultados al Hospital y trata `422 OUTSIDE_SCHEDULE` como rechazo definitivo ([ADR-024](adr/ADR-024-consumo-turnos-ampliado.md), que reemplaza parcialmente a ADR-019). Car Cruds mantiene el seguimiento local y no ejecuta cancelaciones externas.

## 7. Mensajería, índice y caché

Flota utiliza outbox embebido en el documento MongoDB, con máximo 128 pendientes: si está lleno se rechaza el cambio antes de confirmar. El indexador consulta la versión vigente y actualiza Solr condicionalmente; duplicados y mensajes atrasados no deben retroceder la proyección. Se configuraron colas y entrega durable. El historial de Clientes reintenta con esperas diferidas, aparta los fallidos con su motivo, alerta y se reprocesa con `cmd/historyreplay`. La cola `fleet.indexer.dlq` del indexador no tiene herramienta de reproceso: el índice se reconstruye desde MongoDB.

Solr se actualiza ante cambios sin esperar búsquedas. El [recorrido de CI](adr/ADR-006-busqueda.md#medición-de-operación-normal--9-de-noviembre-de-2026) midió alta, actualización y baja desde antes de cada escritura HTTP: las tres quedaron visibles en menos de 5 s, una cota superior del retraso desde commit en operación normal. 07/12: bajo carga (16 vehículos en paralelo y 32 lectores, laboratorio) las 96 transiciones fueron visibles en menos de 5 s, con un máximo de 1,32 s ([D6](adr/ADR-006-busqueda.md#medición-bajo-carga--7-de-diciembre-de-2026)). Falta medir la frescura durante la recuperación del broker y una reconstrucción. La reconstrucción inicial reencola la fuente en el mismo core y se verificó su resultado; el índice nuevo con intercambio controlado permanece previsto.

Redis utiliza TTL de 60 s en fichas y marcas de versión sin TTL. Lua impide un llenado anterior tras invalidación exitosa y mientras Redis conserva la marca. `volatile-lru` protege las marcas de expulsión; una prueba real con 69 expulsiones preservó V2 y rechazó V1. Las marcas crecen en memoria: falta una política de limpieza. Pérdida/vaciado de Redis elimina esa garantía; OOM o indisponibilidad habilitan fallback acotado. La tarifa autoritativa sigue en MongoDB. La comparación caliente/fallback registró cero lecturas de ficha MongoDB durante 8461 hits y 7395 lecturas fuente con Redis detenido. Todas las respuestas fueron 200; la latencia no mejoró uniformemente. [D7](adr/ADR-007-cache.md) conserva método y números. 07/12: las fases fría, caliente y deshabilitada ya se midieron (10/11 y auditoría final). La caché caliente eliminó las lecturas de fichas a MongoDB (≈ 1494/s sin caché) con p95 similar: su beneficio observable es la descarga de la fuente, no la latencia.

## 8. Balanceo, resiliencia y observabilidad

NGINX distribuye a dos réplicas con detección pasiva. Los tiempos e intentos están en [D12](adr/ADR-012-balanceo-carga.md); el límite de lectura del proxy mide inactividad, no un deadline total. Desde el 11 de noviembre, NGINX vuelve a resolver `fleet-a` y `fleet-b` por el DNS de Docker cada 10 s (`resolver 127.0.0.11`, `zone` y `resolve`). Antes conservaba las direcciones del arranque: con la secuencia de actualización de Azure, reproducida en laboratorio, una dirección reasignada a Clientes recibía tráfico de Flota. La corrección se reprodujo en laboratorio y la auditoría la verificó en Azure; no es un registro de servicios. Alquileres limita las validaciones internas de confirmación a 1 s por llamada y conserva el presupuesto propio. Dos réplicas no eliminan los puntos únicos de gateway, LB y fuentes.

Se implementaron deadlines, bulkheads, pools, fallback, outbox y un circuit breaker en la caché de Flota (cinco fallas consecutivas lo abren por 2 s; después pasa una sola sonda). Solr caído afecta búsqueda; Redis caído permite lectura fuente; broker detenido conserva pendientes. Los ensayos completos y sus límites se registran en [D10](adr/ADR-010-resiliencia.md). La prueba real histórica del Hospital y la aceptación aún pendiente de Gimnasio están documentadas en la matriz de Entrega 3.

Logs JSON y trazas HTTP propagan request ID, identidad de instancia y contexto. Jaeger exportó una traza de reserva con siete spans en cuatro servicios. Las métricas tienen rutas estables y exposición interna. La superposición de observabilidad agrega Prometheus (recolección cada 5 s y nueve reglas de alerta, con objetivos de servicio en D11) y un tablero de Grafana con distribución por réplica de Flota; el contexto de traza por AMQP sigue pendiente. [D11](adr/ADR-011-observabilidad.md) diferencia instrumentación de operación.

[D13](adr/ADR-013-capacidad-costos.md) registra la primera carga de disponibilidad, el límite de admisión de gateway, una alternativa y estimación de laboratorio cloud. 07/12: la auditoría final midió hasta 128 trabajadores en un equipo de 22 CPU lógicas. El límite principal es la admisión de 64 del gateway y el siguiente es Alquileres. Las cifras de laboratorio no se extrapolan a la VM. El costo real de Azure no está registrado; D13 enumera los datos necesarios para estimarlo.

## 9. Limitaciones conocidas y deuda técnica aceptada

Actualizado el 11 de noviembre de 2026 para la presentación grupal y revisado el 7 de diciembre de 2026 para la defensa (las filas marcadas «07/12» reemplazan el texto anterior, conservado en Git). Cada fila indica si es una limitación externa, una deuda aceptada conscientemente o un pendiente de operación.

| Tema | Situación actual | Tipo | Mitigación o próximo paso |
| --- | --- | --- | --- |
| Publicación cloud | Azure ejecuta `main` `309a443` con 16 contenedores; HTTPS, interfaz, API y OpenAPI 0.5.0 en JSON verificados ([DESPLIEGUE](DESPLIEGUE.md#verificación-en-azure-del-11112026)). 07/12: la revisión final de la rama no está desplegada | Pendiente de operación | Integrar en `main` y aplicar [DESPLIEGUE §6.J](DESPLIEGUE.md#j-actualizar-la-vm-a-la-revisión-final-de-la-rama-featureauth-security-improvements-preparado-no-ejecutado); mantener la VM hasta finalizar la evaluación |
| Gimnasio | Lista propia, estado, recepción de evidencia e informe publicados en Azure; las consultas responden. Falta la evidencia de aceptación desde el backend del Gimnasio | Externa | Ejecutar la [prueba conjunta](contracts/INTEGRACION_GIMNASIO.md#prueba-conjunta) desde su backend y registrar la evidencia |
| Hospital | Conectado a la API publicada del grupo de Octi: un turno real reservado, confirmado, consultado y facturado una sola vez ([evidencia](evidence/hospital-live-2026-11-10.json)) | Resuelto | Configurado en Azure; las consultas se verificaron. Falta la aceptación formal |
| Caída de Redis | Las lecturas siguen respondiendo desde MongoDB. Un circuit breaker evita esperar el deadline de 150 ms en cada lectura: con concurrencia 1 pasó de p50 155 ms a 1,6 ms ([antes](evidence/cache-comparison-2026-11-09.json), [después](evidence/cache-breaker-2026-11-09.json)) | Resuelto | La invalidación no se omite nunca; alerta `CacheFlotaSinRedis` |
| Marcas de versión en Redis | No tienen TTL y crecen con la cantidad de vehículos | Deuda aceptada | Política de limpieza; aceptable con la flota de laboratorio |
| Identidad | 07/12: cuentas personales con JWT Ed25519 de 15 min y refresh rotativo; roles `client`, `employee` y `admin` ([ADR-022](adr/ADR-022-autenticacion-jwt.md)). El access JWT sigue válido hasta vencer tras el logout o un cambio de rol. Las credenciales por aplicación se conservan para integraciones y no vencen | Deuda aceptada | Lista de revocación o TTL menor si se requiere revocación inmediata; rotar credenciales técnicas por despliegue |
| Escrituras sin idempotencia | 07/12: alta de empleado y edición de empleado (sin versión, último escritor gana). El mantenimiento admite `Idempotency-Key` opcional | Deuda aceptada | La interfaz bloquea reenvíos inciertos y pide verificar antes de repetir |
| API incompleta | 07/12: el listado de reservas es por conductor; no hay listado general ni cancelación de mantenimiento. Clientes ya admite edición de nombre y estado (baja lógica) y el mantenimiento tiene consulta de agenda | Deuda aceptada | Consulta por código o ID; la interfaz no simula operaciones inexistentes |
| Puntos únicos de falla | Una VM, un gateway, un balanceador y una instancia de cada almacén | Deuda aceptada (D13) | Dos réplicas de Flota; la alta disponibilidad queda fuera del laboratorio |
| Direcciones del balanceador | NGINX conservaba las IP del arranque; tras una actualización parcial, una IP reasignada a Clientes recibía tráfico de Flota (síntoma en Azure, causa reproducida en laboratorio) | Resuelto | Resolución DNS dinámica cada 10 s ([D12](adr/ADR-012-balanceo-carga.md)); durante esa validez puede persistir una dirección vieja |
| Observabilidad | 07/12: logs JSON, trazas HTTP en Jaeger, Prometheus con nueve alertas, objetivos de servicio y tablero de Grafana ([D11](adr/ADR-011-observabilidad.md)). Sin canal de notificación saliente (decisión de D11), sin contexto de traza por AMQP y sin alerta de retraso del índice. No habilitado en Azure | Deuda aceptada | Propagación de trazas por mensajería; habilitar la superposición en la VM si el equipo lo decide |
| CI y kernel | El runner `ubuntu-24.04` usa el kernel `7.0.0-1017-azure` y MongoDB 8.x se niega a iniciar en kernels 6.19 o superiores ([SERVER-121912](https://jira.mongodb.org/browse/SERVER-121912), [SERVER-136848](https://jira.mongodb.org/browse/SERVER-136848)). La CI usa MongoDB 7.0 mediante [compose.ci.yaml](../compose.ci.yaml); sobre `main` `309a443` aprobaron todos los trabajos ([backend](https://github.com/Gerpeirone/Car-Cruds/actions/runs/43055829684), [frontend](https://github.com/Gerpeirone/Car-Cruds/actions/runs/43055829457)) | Externa, mitigada | La CI prueba una versión mayor distinta de la de local y VM; volver a 8 cuando MongoDB corrija la detección. La VM debe usar un kernel menor que 6.19 ([DESPLIEGUE](DESPLIEGUE.md)) |
| Operación | Respaldo manual documentado en [DESPLIEGUE §6](DESPLIEGUE.md#6-actualizar-la-vm-de-azure); sin respaldos programados ni retención de eventos. 07/12: el reproceso de la cola de fallidos del historial existe (`cmd/historyreplay`); la del indexador se resuelve reconstruyendo el índice | Pendiente | D10 y D11 |
| Evidencia | 07/12: caché fría, caliente y deshabilitada; frescura bajo carga (máx. 1,32 s); carga hasta 128 trabajadores; caídas de Redis, RabbitMQ y la base de Clientes, medidas en laboratorio ([auditoría final](AUDITORIA-FINAL.md)). Nada de esto se midió en Azure. Cobertura: backend 66,4 % de servicios e `internal/` y frontend 75,6 % de sentencias ([CUMPLIMIENTO-ENUNCIADO](CUMPLIMIENTO-ENUNCIADO.md)) | Deuda aceptada | Repetir en Azure sólo si la cátedra lo requiere |
| Revisión | Aceptación del equipo y de la cátedra; toda integración a `main` requiere aprobación del equipo mediante pull request. 07/12: la retirada de licencias ([ADR-023](adr/ADR-023-retirada-licencias.md)) modifica el alcance aprobado y no tiene aprobación docente registrada | Pendiente | Ver [AGENTS.md](../AGENTS.md); confirmar el cambio de alcance con la cátedra |

## 10. Referencias e historial

[Enunciado](../Enunciado%20TP%20Final.md), [SPEC](../SPEC.md), [BACKLOG](BACKLOG.md), [REQUERIMIENTOS](REQUERIMIENTOS.md) e [índice ADR](adr/README.md). Material en `clases.zip`: teoría 02, 03, 04, 05, 06, 07 y 08; prácticas Repository, caché, RabbitMQ, Solr y NGINX.

Los ADR-001/003/005/008 conservan su cuerpo histórico y fueron reemplazados por ADR-014/015/016/017. ADR-018 sustituye el alcance de personal de ADR-014/015 y revisa ADR-016/017/009; las decisiones técnicas restantes se conservan. ADR-024 reemplaza parcialmente a ADR-019 en el consumo del Hospital. El registro retirado ADR-018 «alta del gimnasio» se conserva como historia ([índice ADR](adr/README.md#registros-retirados)). Las nuevas API propias no renombran el contrato del mock.

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.1 | 7 de octubre de 2026 | Diseño inicial de tres servicios |
| 0.2 | 10 de octubre de 2026 | Empleados, integración administrativa y balanceador |
| 0.3 | 14 de octubre de 2026 | Arquitectura del backend implementado y límites de evidencia/operación |
| 0.5 | 9 de noviembre de 2026 | Frontend completo, Caddy con interfaz y limitaciones/deuda técnica para la presentación grupal |
| 0.6 | 11 de noviembre de 2026 | Despliegue en Azure verificado, CI de `309a443`, resolución DNS del balanceador y diferencia entre Azure y laboratorio |
| 0.7 | 7 de diciembre de 2026 | Estado de la rama frente a Azure, historial con reproceso, nueve alertas y limitaciones revisadas para la defensa |
| 0.8 | 9 de diciembre de 2026 | Figura 4 de distribución por entorno (local y Azure) con observabilidad y Caddy; frescura y caché medidas, capacidad, cobertura del frontend, identidad por cuenta, D9 en ADR-024 y cola de fallidos del indexador |

## Identidad y autorización

El registro inicia una sesión real con JWT Ed25519 de 15 minutos y refresh rotativo en PostgreSQL. Gateway y servicios verifican la identidad. El alta de vehículos exige rol autorizado y patente única en MongoDB. Consultar el flujo, las variables, la compatibilidad y el guion de defensa en [Seguridad y autenticación](SEGURIDAD-AUTENTICACION.md).
