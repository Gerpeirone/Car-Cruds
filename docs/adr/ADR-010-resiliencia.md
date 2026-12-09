# ADR-010 — Resiliencia y resultados desconocidos

> **Auditoría final — 07/12/2026:** se verificaron la recuperación del outbox con RabbitMQ detenido y la deduplicación de reentregas. Una demora de unos 5 s del almacenamiento de Clientes envía `RentalCompleted.v1` a la DLQ tras tres intentos, sin alerta ni reproceso: el historial no se escribe. Con Redis detenido y 64 trabajadores, 3 de 31.851 lecturas recibieron `503 SOURCE_BUSY` por el cupo de 32 lecturas por réplica. Ambos casos quedan abiertos para decisión; ver [auditoría final](../AUDITORIA-FINAL.md).

> **Correcciones autorizadas — 07/12/2026:** la pérdida de historial quedó resuelta por la [revisión de ADR-016](ADR-016-comunicacion-v2.md#revisión--7-de-diciembre-de-2026-reintentos-diferidos-del-historial). En el entorno aislado, caídas de 10 s y 75 s de la base de Clientes se recuperaron sin pasar por la DLQ, y el agotamiento de la política terminó en la cola de fallidos con alerta y reproceso sin duplicados. El caso `SOURCE_BUSY` continúa abierto. Ver [auditoría final, §15](../AUDITORIA-FINAL.md#15-correcciones-autorizadas-del-7-de-diciembre).

> **Circuit breaker de caché — 09/11/2026:** Flota envuelve Redis con un breaker ([breaker.go](../../services/fleet/breaker.go)). Cinco fallas consecutivas lo abren por 2 s; después pasa una sola sonda, y un éxito lo cierra. Solo se cortan lecturas y llenados: la invalidación siempre se intenta. Con Redis detenido y concurrencia 1, la ficha pasó de p50 155 ms a 1,6 ms ([evidencia](../evidence/cache-breaker-2026-11-09.json)). Las métricas `fleet_cache_breaker_state` y `fleet_cache_breaker_openings_total` alimentan la alerta `CacheFlotaSinRedis`.

> **Complemento clínico — 23/10/2026:** [ADR-019](ADR-019-consumo-turnos-socios.md) concreta timeout 100 ms–5 s (inicial 2 s), ocho llamadas simultáneas, un intento por acción explícita y espera durable ante incertidumbre/429. Conserva resultado desconocido sin reintentos automáticos. No modifica las evidencias históricas de este documento.

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D10: resiliencia |
| Versión documental | 0.4 |
| Fecha | 7 de diciembre de 2026 (conservación del cupo de lectura de Flota) |
| Estado | Protecciones, circuit breaker de caché, reintentos diferidos del historial y fallas locales verificados; falla del proveedor externo pendiente de ensayo conjunto |
| Hito | Entrega 2 — 23 de octubre de 2026 |

## 1. Contexto

Una dependencia lenta retiene recursos y puede degradar operaciones independientes. Un timeout interrumpe la espera, pero no prueba que una reserva o solicitud externa haya fracasado. La clase 7 exige políticas por operación y degradación semánticamente honesta.

## 2. Decisión

Se proponen deadline extremo a extremo, timeout por intento, **Circuit Breaker** por dependencia/operación y límites de concurrencia o **Bulkhead** donde una dependencia pueda saturar recursos. El circuito tendrá estados cerrado, abierto y semiabierto; ventana, volumen mínimo y umbrales se fijarán con evidencia. Errores de validación no cuentan como caída.

Las lecturas transitorias podrán tener un reintento acotado con backoff y variación si resta presupuesto. Habrá un dueño único del reintento; gateway, LB y cliente no multiplicarán intentos independientemente. Los comandos externos no se repetirán sin garantía idempotente acordada.

| Dependencia o falla | Comportamiento previsto |
| --- | --- |
| Clientes, tarifa de Flota o base de Alquileres indisponible | No confirmar una nueva reserva sin validación y escritura durable |
| Respuesta de reserva perdida | Consultar estado o repetir misma intención con la clave idempotente, conservando resultado desconocido hasta resolver |
| Una réplica de Flota caída | LB dirige futuras solicitudes a réplica elegible; los intentos deben caber en el presupuesto |
| LB o base compartida de Flota caída | Catálogo/confirmación pueden fallar; dos réplicas no eliminan esta dependencia |
| Redis caída | Lectura autoritativa con capacidad acotada; si no alcanza, degradación controlada |
| Solr caída | Búsqueda no disponible; lectura por identificador y confirmación independiente del índice |
| RabbitMQ o indexador indisponible | Outbox conserva pendientes; proyecciones atrasadas observables y recuperación posterior |
| Clínica lenta, error o respuesta inválida | Empleados informa pendiente/indeterminado; no inventa confirmación ni ausencia de turno |
| Información de Gimnasio ausente o incompleta | Informe identifica período sin evidencia suficiente; no deduce no uso |
| Persistencia de Empleados caída | No acusar recepción durable ni guardar un informe ficticio |

Los informes administrativos podrán conservar evidencia previa con su origen, fecha y alcance visible cuando sea válido usarla. La ausencia de evidencia reciente no se interpreta como un resultado negativo confirmado. Clínica no forma parte del camino crítico de reserva.

Mensajería tendrá ACK tras efecto durable, reintentos limitados y cola de fallidos con dueño y reproceso. Un Circuit Breaker protege llamadas; no sustituye outbox, idempotencia ni DLQ.

## 3. Alternativas consideradas

Reintentos ilimitados amplifican saturación. Un circuito único para todas las operaciones bloquea capacidades sanas. Responder éxito vacío oculta una falla. Escalar réplicas ante una base o proveedor común saturado puede empeorar la carga.

## 4. Consecuencias y validación

Se agregan estados observables y configuración que requiere calibración. La sección de avance distingue las protecciones implementadas de las propuestas pendientes. Ensayar caída/lentitud de Clínica, una réplica de Flota, Redis y broker con hipótesis y condición de detención. Registrar impacto, detección, recuperación y acciones en `docs/POSTMORTEM.md`; comprobar ausencia de duplicación, límites de espera y preservación de operaciones independientes.

## Avance de implementación — 14 de octubre de 2026

Se implementaron deadlines HTTP/AMQP, límites de concurrencia y pools, fallback Redis hacia MongoDB, outbox y colas de fallidos. El gateway rechaza sobre su límite de 64 solicitudes; la lectura autoritativa no depende de caché ni índice. Circuit Breaker no está implementado. La suite verifica cancelación/validación del transporte y publicación bloqueada; el recorrido confirma idempotencia y efecto único. El [ensayo real](../evidence/resilience.json) verificó fallback Redis, retirada/recuperación de Flota B y recuperación de RabbitMQ/Solr; [POSTMORTEM](../POSTMORTEM.md) registra impacto y acciones. El [mensaje incompatible](../evidence/message-failure.json) llegó a DLQ con motivo rejected. Quedan reproceso de negocios, alerta, fallas de fuentes compartidas y escenarios externos. Clínica/gimnasio siguen sin contrato ni ensayos.

## Revisión — 7 de diciembre de 2026: cupo de lectura de Flota (`SOURCE_BUSY`)

**Contexto.** Con Redis detenido, cada lectura de ficha va a MongoDB. Flota limita a 32 las lecturas concurrentes por réplica ([service.go](../../services/fleet/service.go)) y responde `503 SOURCE_BUSY` cuando el cupo está lleno. El gateway admite 64 solicitudes y NGINX reparte en round-robin: una réplica puede recibir momentáneamente más de 32. La auditoría final observó 3 rechazos sobre 31.851 lecturas con 64 trabajadores, ninguno con Redis activo y ninguno con 32 trabajadores.

**Decisión.** Se conserva el cupo y su rechazo explícito.

**Justificación.** Ante la pérdida de la caché, el cupo impide que todas las lecturas se trasladen a la base compartida, que también atiende a Alquileres (tarifa autoritativa) y al indexador. Un rechazo rápido y clasificado (`SOURCE_BUSY`, distinto de un error interno) es preferible a una espera sin límite. La frecuencia observada (0,009 %) no justifica eliminarlo.

**Alternativas no adoptadas, con su costo.**

| Alternativa | Costo |
| --- | --- |
| `least_conn` en el balanceador | Cambia D12, que se verificó con round-robin; no garantiza el cupo, sólo reduce la probabilidad |
| Cupo de 64 por réplica (igual al gateway) | Duplica la presión máxima sobre MongoDB durante la caída de Redis |
| Reintento único de la lectura en NGINX ante 503 | `proxy_next_upstream` con 503 reintentaría también errores de otro origen; requiere distinguirlos |

**Consecuencias.** El cliente puede recibir un 503 breve durante una caída de Redis con alta concurrencia; la interfaz lo muestra como indisponibilidad temporal. Si cambian la flota o la carga esperada, la decisión se revisa con una medición equivalente.

## 5. Referencias e historial

Material en `clases.zip`: `teoria/07-resiliencia.md`, `teoria/03-cache.md`, `teoria/04-comunicacion-asincrona.md` y `practica/clase-7-balanceo-nginx.md`. [D5](ADR-016-comunicacion-v2.md), [D9](ADR-009-consumo-clinica.md), [D12](ADR-012-balanceo-carga.md).

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.2 | 10 de octubre de 2026 | Primera propuesta de protección y degradación por dependencia |
| 0.3 | 14 de octubre de 2026 | Implementación propia, evidencia local y pendientes registrados |
| — | 23 de octubre de 2026 | Nota del complemento clínico de [ADR-019](ADR-019-consumo-turnos-socios.md), sin cambio de versión |
| — | 9 de noviembre de 2026 | Nota del circuit breaker de caché de Flota (`breaker.go`: cinco fallas consecutivas, apertura de 2 s, una sonda), sin cambio de versión; registrada en este historial el 9 de diciembre de 2026 |
| 0.4 | 7 de diciembre de 2026 | Conservación justificada del cupo de lectura de Flota y estado actualizado |
