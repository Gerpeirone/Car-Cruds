# ADR-011 — Observabilidad, primera versión

> **Tablero y alertas — 09/11/2026:** [compose.observability.yaml](../../compose.observability.yaml) agrega Prometheus v3.5.0 (recolección cada 5 s de los siete procesos con el token de servicio) y Grafana 12.1.1 con el tablero «Car Cruds · Operación». Hay cinco reglas: servicio caído, 5xx mayor al 5 %, p95 del gateway mayor a 1 s, breaker de caché abierto e invalidación fallida. En el [simulacro](../evidence/alert-drill-2026-11-09.json), la alerta de Redis se disparó a los 26 s y se resolvió 15 s después de restaurarlo. Falta un canal de notificación saliente y el contexto de traza por AMQP.

> **Historial de clientes — 07/12/2026:** se agregan las métricas `customers_history_*` (resultados, motivos de descarte, profundidad de colas y conexión del consumidor), cuatro alertas (`HistorialMensajesFallidos`, `HistorialReintentosAgotados` crítica, `HistorialReintentosPendientes` y `ConsumidorHistorialDesconectado`) y cinco paneles. Su activación y resolución se verificaron en el entorno aislado; ver [auditoría final, §15](../AUDITORIA-FINAL.md#15-correcciones-autorizadas-del-7-de-diciembre). Sigue faltando un canal de notificación saliente.

> **Complemento clínico — 23/10/2026:** [ADR-019](ADR-019-consumo-turnos-socios.md) conserva la instrumentación HTTP y correlación en el adaptador autenticado, sin publicar claves. Su validación nueva y cualquier traza se registran separadamente; este complemento no agrega un tablero ni una evidencia de traza.

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D11: observabilidad |
| Versión documental | 0.5 |
| Fecha | 9 de diciembre de 2026 (corrección de metadatos; objetivos y alertas del 7 de diciembre) |
| Estado | Logs, métricas, trazas, tablero y alertas operativos en local; objetivos de servicio y criterios de alerta definidos (revisión del 7 de diciembre) |
| Hito | Entrega 2 — 23 de octubre de 2026 |
| Madurez | Logs JSON, métricas Prometheus, trazas HTTP en Jaeger, tablero de Grafana y nueve alertas en local. Sin contexto de traza por AMQP, sin canal de notificación (decisión de la revisión del 7 de diciembre) y sin Prometheus/Grafana en Azure |

## 1. Contexto

Debe poder reconstruirse una operación entre gateway, LB, servicios, almacenes y proveedor sin inspección manual aislada. Se necesita evidencia de balanceo, carga, retraso de proyecciones y fallas; la primera instrumentación HTTP está disponible; las condiciones externas y de operación requieren ampliación.

## 2. Decisión

Se proponen logs estructurados, métricas, trazas distribuidas y un tablero. Cada operación tendrá correlación interna. La propagación a Clínica depende de que su contrato la admita; en caso contrario se registra el tramo local sin afirmar una traza del proveedor.

Los logs incluirán servicio, instancia, operación, duración, resultado y correlación. No contendrán tokens, credenciales, diagnósticos, documentos completos ni cargas personales del consumidor. El identificador de instancia será técnico; las dimensiones de métricas evitarán identificadores de persona, vehículo y solicitud de alta cardinalidad.

| Indicador | Uso previsto |
| --- | --- |
| Tasa, latencia p50/p95/p99 y errores por operación | Estado general y degradación |
| Solicitudes por réplica y destino del LB | Comprobar distribución y retirada de réplicas |
| Timeouts, reintentos, circuitos y rechazos por límite | Evidencia de contención de fallas |
| Hit rate, errores de Redis y accesos a MongoDB | Comparar beneficio y costo de caché |
| Retraso de índice, antigüedad de outbox y cola/DLQ | Observar proyecciones y recuperación |
| Conflictos e idempotencia de reservas | Distinguir rechazo de negocio de falla técnica |
| Integraciones administrativas pendientes/indeterminadas | Hacer visible evidencia faltante por dependencia, sin exponer datos personales |

El tablero agrupará salud del flujo de reserva, catálogo/búsqueda, mensajería, réplicas y flujo administrativo. Los traces de reserva atravesarán gateway → Alquileres → Clientes y LB/Flota; los del caso clínico mostrarán gateway → Empleados → adaptador de Clínica, con la limitación externa indicada.

### Objetivo de servicio y alertas propuestos

Como objetivo inicial de latencia, las confirmaciones de reserva deberían resolverse dentro del presupuesto de 5 segundos de D5 en operación normal. Conflictos de negocio esperados no se clasificarán como indisponibilidad. Ventana, percentil objetivo y porcentaje de disponibilidad aún deben fijarse con una línea base.

Se propone alertar ante ausencia de réplicas elegibles de Flota, acumulación sostenida de outbox/DLQ, retraso de índice superior al objetivo de 5 segundos y aumento sostenido de errores/timeouts de un flujo. Ventanas, umbrales y destinatarios se definirán antes del ensayo. Esto es un plan, no alertas activas.

## 3. Alternativas consideradas

Solo logs no acredita distribución ni tendencias. Solo métricas no explica una operación concreta. Trazas sin correlación o que expongan datos personales agregan costo y poca utilidad. No se selecciona una plataforma por sus paneles sin definir primero las preguntas operativas.

## 4. Consecuencias y validación

Se requiere seleccionar colector, almacenamiento, visualización, retención y muestreo. Hay resultados y una exportación operativa; no se acredita un SLO sostenido. La entrega 2 necesita logs correlacionados y primera traza del flujo implementado: esta decisión documental no sustituye esa evidencia.

Validar correlación, ausencia de datos sensibles, métricas por instancia, activación de alerta y recorrido de una falla controlada. Conservar evidencia reproducible del ensayo.

## Avance de implementación — 14 de octubre de 2026

Los servicios y gateway emiten logs JSON con request ID e instancia e instrumentan métricas internas y trazas HTTP. Jaeger devolvió una traza real de reserva con siete spans enlazados en gateway, Alquileres, Clientes y Flota. NGINX propaga el contexto y registra upstream; no genera spans propios. La exportación está en [trace-reservation.json](../evidence/trace-reservation.json). El contexto de traza no se propaga todavía en mensajes RabbitMQ; esos efectos se vinculan por event ID. No se desplegaron colector Prometheus, tablero ni alertas. Los SLO de diseño no se consideran satisfechos por esta primera traza.

## Revisión — 7 de diciembre de 2026: objetivos de servicio y criterios de alerta

**Contexto.** La sección 2 dejaba ventana, umbrales y alertas como plan. Desde el 9 de noviembre, `compose.observability.yaml` agrega Prometheus (recolección y evaluación cada 5 s sobre los siete procesos) y Grafana con el tablero «Car Cruds · Operación». El 7 de diciembre se sumaron las alertas del historial de Clientes y los paneles de balanceo de Flota. Esta revisión fija los objetivos con los que se evalúan esas señales.

**Objetivos de servicio del laboratorio.** Se derivan de los presupuestos ya decididos en D5, D6 y D13 y se miden con las métricas existentes. No se declara un porcentaje de disponibilidad mensual: no existe una operación continua que permita medirlo.

| Objetivo | Indicador (métrica) | Umbral | Evidencia medida |
| --- | --- | --- | --- |
| Procesos disponibles | `up{job="car-cruds"}` por instancia | 1 en los siete procesos | Panel «Servicios respondiendo»; simulacro del 9/11 y caídas del POSTMORTEM |
| Errores técnicos acotados | 5xx / total por servicio (`car_cruds_http_requests_total`) | ≤ 5 % en ventanas de 1 min. Los 409 de negocio no cuentan | 0 respuestas 503 en 480 reservas concurrentes en vivo; 503 del bulkhead sólo por encima de 64 solicitudes en vuelo ([D13](ADR-013-capacidad-costos.md)) |
| Latencia de la entrada | p95 de `car_cruds_http_duration_seconds` en el gateway | ≤ 1 s en ventanas de 2 min | p95 entre 53,7 ms y 208,3 ms de 32 a 128 trabajadores ([auditoría §5.1](../AUDITORIA-FINAL.md#51-bulkhead-del-gateway-aislado-v1availability-rol-client-15-s-por-etapa)) |
| Confirmación de reserva | Duración del handler de Alquileres | ≤ 5 s (presupuesto de D5); conflicto 409 inmediato | 32 competidores resueltos sin 503 tras la corrección de D4 |
| Frescura de búsqueda | Alta, cambio y baja visibles en Solr | ≤ 5 s desde antes de la escritura (D6) | Máximo 1324,7 ms bajo carga ([auditoría](../AUDITORIA-FINAL.md)); medido por prueba, sin métrica continua |
| Historial de clientes | Colas `customers_history_queue_messages` | Cola de fallidos en 0; reintentos resueltos dentro de la política (≈ 9 min) | Caídas de 10 s y 75 s recuperadas sin DLQ ([ADR-016](ADR-016-comunicacion-v2.md)) |

**Criterios de alerta.** Las nueve reglas de [alerts.yml](../../infra/prometheus/alerts.yml) se ven en Prometheus (`/alerts`) y en los paneles «Alertas activas» de Grafana.

| Alerta | Condición y duración | Severidad | Respuesta esperada |
| --- | --- | --- | --- |
| `ServicioCaido` | `up == 0` durante 30 s | Crítica | Identificar la instancia; con una réplica de Flota caída, el balanceador sigue con la otra |
| `ErroresServidorAltos` | > 5 % de 5xx por servicio durante 1 min | Advertencia | Distinguir el bulkhead (503 de admisión) de una dependencia caída con logs y trazas |
| `LatenciaGatewayAlta` | p95 del gateway > 1 s durante 2 min | Advertencia | Revisar el panel de latencia por servicio y la traza de la operación lenta |
| `CacheFlotaSinRedis` | Breaker de caché abierto durante 15 s | Advertencia | Restablecer Redis; Flota sirve desde MongoDB con capacidad acotada |
| `InvalidacionDeCacheFallida` | Alguna invalidación fallida en 5 min | Advertencia | Puede servirse una ficha anterior hasta el TTL de 60 s |
| `HistorialReintentosPendientes` | Mensajes en espera de reintento durante 30 s | Advertencia | Restablecer PostgreSQL de Clientes; el consumidor se recupera solo |
| `HistorialMensajesFallidos` | Mensajes en la cola de fallidos durante 15 s | Advertencia | Inspeccionar con `cmd/historyreplay` |
| `HistorialReintentosAgotados` | Algún evento agotó la política en 15 min | Crítica | Restablecer el almacenamiento y reprocesar |
| `ConsumidorHistorialDesconectado` | Sin sesión con RabbitMQ durante 1 min | Advertencia | Revisar el broker y Clientes |

**Notificación.** No se agrega un canal externo (Alertmanager, correo o chat). El enunciado pide el tablero y la alerta que se usarán en la presentación, no un canal de guardia. Un canal agregaría un servicio, credenciales de terceros y destinatarios que el laboratorio no tiene. Se acepta que la detección requiere mirar el tablero; si el sistema pasa a una operación con guardia, se incorporará Alertmanager con un único receptor.

**Límites.** Sin alertas para el retraso del índice, la antigüedad del outbox de Flota o la cola `fleet.indexer.dlq`: la frescura se verifica por prueba. El contexto de traza no se propaga por AMQP; los eventos se vinculan por `eventId`. Prometheus y Grafana corren en local; en Azure no están habilitados ([DESPLIEGUE §7](../DESPLIEGUE.md#7-pendientes)).

## 5. Referencias e historial

Material en `clases.zip`: `teoria/04-comunicacion-asincrona.md`, `teoria/06-gateway-lb-discovery.md`, `teoria/07-resiliencia.md` y `practica/clase-7-balanceo-nginx.md`. [D5](ADR-016-comunicacion-v2.md), [D12](ADR-012-balanceo-carga.md).

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.2 | 10 de octubre de 2026 | Primera versión de señales, tablero y objetivos por validar |
| 0.3 | 14 de octubre de 2026 | Implementación propia, evidencia local y pendientes registrados |
| 0.4 | 7 de diciembre de 2026 | Objetivos de servicio, criterios de alerta y decisión sobre el canal de notificación |
| 0.5 | 9 de diciembre de 2026 | Fila «Madurez» alineada con el estado vigente; la nota del 9 de noviembre («cinco reglas») conserva el número de esa fecha |
