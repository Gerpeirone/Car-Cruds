# ADR-016 — Comunicación entre servicios, revisión 2

> **Cola de fallidos del indexador — 09/12/2026:** la sección 2 propone, para todos los consumidores, una cola de fallidos con responsable, alerta y reproceso controlado. La revisión del 7 de diciembre lo implementa solo para el historial de Clientes. El indexador de Flota mantiene otra política ([worker.go](../../services/fleet/worker.go)):
>
> - Un mensaje fuera de contrato, o de un vehículo inexistente en MongoDB, va directamente a `fleet.indexer.dlq` mediante `carcruds.dlx`.
> - Una falla de lectura o de escritura en Solr se reintenta dentro del proceso hasta tres veces, con esperas de unos 200 y 400 ms más variación, y luego va a la misma cola.
> - Esa cola no tiene alerta ni herramienta de reproceso. La recuperación prevista es reconstruir el índice desde MongoDB con `POST /v1/vehicles/reindex`, porque el indexador relee la fuente y no depende del contenido del mensaje.
>
> Este límite figura en [D11](ADR-011-observabilidad.md) y en [ARCHITECTURE §7](../ARCHITECTURE.md#7-mensajería-índice-y-caché). Las versiones vigentes de los contratos propios son Empleados 0.5.0 y administración clínica 0.4.0 ([ADR-024](ADR-024-consumo-turnos-ampliado.md)). Las notas siguientes conservan las versiones de su fecha. Las filas de Gimnasio de la sección 2 («por acordar») quedaron definidas en [ADR-017](ADR-017-contrato-empleados.md).

> **Auditoría final — 07/12/2026:** tres reentregas del mismo evento y otro `eventId` para la misma devolución conservaron una sola entrada de historial y no afectaron la DLQ. La política de tres intentos seguida de DLQ carece de alerta y de reproceso: una demora transitoria de almacenamiento deja el historial sin escribir. Requiere decisión del equipo; ver [auditoría final](../AUDITORIA-FINAL.md). **Resuelto el mismo día** por la [revisión de reintentos diferidos](#revisión--7-de-diciembre-de-2026-reintentos-diferidos-del-historial), autorizada por el equipo.

> **Complemento vigente — 23/10/2026:** [ADR-019](ADR-019-consumo-turnos-socios.md) actualiza el tramo HTTP clínico a Turnos para socios 1.0.0, con clave privada, idempotencia persistida y recuperación explícita. Las notas de migración pendiente siguientes pertenecen al corte anterior; el resto de la comunicación interna y los eventos se conserva.

> **Revisión de alcance — 23/10/2026:** [ADR-018](ADR-018-empleados-sin-candidatos.md) retira candidatos y limita nuevas vinculaciones, intenciones y primer envío de turnos a empleados activos; conserva historia y seguimiento previo de inactivos. Los cuerpos y resultados siguientes mantienen sus fechas históricas. Los contratos propios actuales son personal/gimnasio 0.3.0 y clínica 0.2.0; la lista y membresías del gimnasio no cambian. La migración al contrato Turnos para socios publicado posteriormente por el hospital queda pendiente.

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D5: comunicación |
| Versión documental | 0.5 |
| Fecha | 9 de diciembre de 2026 (política del indexador); reintentos del historial del 7 de diciembre |
| Estado | Comunicación propia implementada; acuerdos externos pendientes |
| Hito | Entrega 2 — 23 de octubre de 2026 |
| Sustituye | [ADR-005](ADR-005-comunicacion.md) |

## 1. Contexto

Las validaciones de una reserva requieren respuesta inmediata. Índice e historial toleran actualización eventual. Gimnasio y Clínica introducen contratos de otros equipos, cuyo mecanismo, identificación, campos y políticas todavía deben acordarse. Se debe preservar la distinción entre falta de evidencia, resultado negativo confirmado y resultado desconocido.

## 2. Decisión

### Interacciones síncronas e integración externa

| Interacción | Propuesta y responsabilidad |
| --- | --- |
| Web → gateway → servicio | HTTPS/JSON en el borde; autenticación en gateway y autorización del recurso en el servicio |
| Alquileres → Clientes | HTTP/JSON para habilitación de conductor |
| Gateway o Alquileres → LB interno → réplica de Flota | HTTP/JSON; ficha y tarifa autoritativas al confirmar, sin caché |
| Gimnasio → gateway → Empleados | Consulta de lista de personal; contrato y protocolo externos por acordar |
| Gimnasio → entrada acordada de Empleados | Información de uso/no uso por período; mecanismo por acordar, sin suponer eventos en RabbitMQ |
| Empleados → Clínica | Adaptador del proveedor; protocolo y operaciones según contrato por publicar |

La llamada clínica sale directamente de Empleados; no atraviesa el frontend ni el gateway propio. Alquileres deja de consumir la capacidad externa prevista de manera genérica en la entrega 1.

Para el flujo de confirmación de reserva se mantienen como presupuestos iniciales hasta 5 segundos totales y hasta 1 segundo para cada llamada interna, sujetos a medición. El LB y cada llamada deben respetar el tiempo restante, incluidos sus intentos. Las consultas exploratorias del catálogo utilizan el perfil separado de [D12](ADR-012-balanceo-carga.md), cuyo deadline total debe calibrarse sobre la configuración vigente; sus límites por fase no amplían el presupuesto de validación de una reserva. Las operaciones clínicas tendrán un presupuesto específico que se acordará después de conocer el contrato y sus consecuencias; no heredan automáticamente el presupuesto de reserva.

Las lecturas podrán tener como máximo un reintento ante falla transitoria si queda presupuesto. El dueño del reintento será único por operación; la configuración del proxy no debe multiplicarlo. Errores de negocio, permisos y datos inválidos no se reintentan. Comandos con resultado desconocido no se repiten automáticamente sin una garantía idempotente acordada.

En Alquileres, la identidad de aplicación, operación y clave delimitan la idempotencia. Misma clave y carga recuperan respuesta original antes de revalidar agenda/precio; otra carga produce conflicto. Resultado y respuesta se guardan juntos. Su retención cubrirá el período admitido de reintentos y, como mínimo, la vida de la reserva. La implementación durable y su evidencia se registran en la sección de avance.

### Comunicación asíncrona interna

Se propone RabbitMQ para `VehicleChanged.v1` de Flota hacia el indexador y `RentalCompleted.v1` de Alquileres hacia el historial de Clientes. La publicación utiliza outbox junto al cambio de negocio. No se agregan eventos sin consumidor y propósito definidos.

La propuesta utiliza entrega al menos una vez, ACK después del efecto durable y consumidores idempotentes. Se definirán colas durables, mensajes persistentes y confirmación del publicador antes de marcar un registro de outbox como publicado. Historial y registro de mensaje procesado se escriben en la misma transacción. El indexador compara versión y aplica cambios de manera atómica para que una entrega tardía no revierta el índice.

Se proponen tres reintentos de mensaje con espera creciente y variación, por validar. Mensajes incompatibles o que agoten la política se apartan en una cola de fallidos, con responsable, alerta y reproceso controlado. La caída del broker retrasa proyecciones y conserva la intención pendiente en outbox.

## 3. Alternativas consideradas

Solo HTTP acopla proyecciones a los consumidores; solo eventos dificulta la confirmación inmediata. Publicar luego de persistir sin outbox puede perder la intención. Usar el broker interno con los equipos externos presupone una infraestructura y contrato no acordados. Reintentar desde varias capas amplifica una falla.

## 4. Consecuencias y validación

Se aceptan consistencia eventual en lecturas derivadas y operación del broker/relay. Deben probarse respuestas perdidas, duplicados, desorden, DLQ y recuperación; trazar gateway, LB, servicio y dependencia. Con Clínica/Gimnasio, validar contratos antes de afirmar compatibilidad y separar información confirmada de pendiente o indeterminada.

## Avance de implementación — 14 de octubre de 2026

El recorrido HTTP por gateway/LB fue verificado con autorizaciones y deadlines. Alquileres aplica máximo 1 s por validación interna de confirmación y conserva respuesta idempotente en PostgreSQL. RabbitMQ transporta VehicleChanged.v1 y RentalCompleted.v1 mediante outbox, mensajes persistentes y confirmación del publicador; ACK se realiza después del efecto. La finalización publicó el evento y produjo un único inbox/historial real en Clientes. No se emite un evento de reserva sin consumidor. El ensayo de detención de RabbitMQ conservó un cambio en MongoDB y permitió observarlo en Solr al recuperar el broker. El mensaje incompatible propio terminó en la cola de fallidos de Clientes; el reproceso de negocios y la política propuesta de esperas/reintentos requieren validación adicional. Los adaptadores externos y la propagación de traza por AMQP siguen pendientes; los presupuestos externos solo se fijarán con el contrato. Ver [POSTMORTEM](../POSTMORTEM.md).

## Revisión — 7 de diciembre de 2026: reintentos diferidos del historial

### Contexto

La sección 2 proponía reintentos con espera creciente, cola de fallidos con alerta y reproceso controlado. La implementación de Clientes hacía tres intentos inmediatos de 1 s (esperas de 100, 200 y 300 ms; ≈ 3,6 s en total) y luego rechazaba el mensaje hacia `customers.rental-history.failed`. La auditoría final demostró que un bloqueo de 5 s del almacenamiento enviaba a la cola de fallidos un `RentalCompleted.v1` válido. El outbox de Alquileres ya figuraba publicado, no existía alerta ni reproceso y el historial quedaba sin escribir de forma silenciosa.

### Decisión

1. **Clasificación.** Un mensaje fuera del contrato (`invalid_contract`) o un error de datos o integridad de PostgreSQL (SQLSTATE clases 22 y 23, por ejemplo un cliente inexistente: `permanent_storage`) no puede resolverse reintentando y va directamente a la cola de fallidos. Cualquier otra falla (conexión, tiempo agotado, base que no admite conexiones, bloqueos, reinicio o configuración) se trata como transitoria.
2. **Un intento por entrega y reintento diferido.** Cada entrega ejecuta un solo intento con plazo de 2 s. Ante una falla transitoria, el consumidor publica una copia persistente en una cola de espera `customers.rental-history.retry.<ms>`, con TTL propio y destino de expiración en la cola principal. Registra `x-carcruds-attempts` y el código del error, espera la confirmación del broker y recién entonces confirma el original. No hay esperas dentro del proceso, reencolado inmediato ni ciclos de reintento que consuman CPU o conexiones.
3. **Política acotada.** Por defecto, esperas de 5 s, 15 s, 30 s, 1 min, 2 min y 5 min: siete intentos en unos 9 minutos. `HISTORY_RETRY_DELAYS` la ajusta con 1 a 10 esperas de entre 1 s y 1 h. El nombre de cada cola incluye su espera, de modo que un cambio de política declara colas nuevas en lugar de entrar en conflicto con las existentes. Las colas principal y de fallidos conservan los argumentos originales.
4. **Cola de fallidos durable con motivo.** Al agotarse la política, el mensaje se publica en la cola de fallidos con `x-carcruds-failure-reason`, `x-carcruds-attempts`, `x-carcruds-last-error` y `x-carcruds-failed-at`, sin contenido sensible adicional. Allí queda hasta una decisión explícita.
5. **Observabilidad.** Métricas `customers_history_messages_total{outcome}`, `customers_history_dead_letters_total{reason}`, `customers_history_queue_messages{queue=main|retry|failed}` y `customers_history_consumer_up`. Alertas `HistorialMensajesFallidos`, `HistorialReintentosAgotados` (crítica), `HistorialReintentosPendientes` y `ConsumidorHistorialDesconectado`, con paneles en el tablero de Grafana.
6. **Reproceso seguro.** `go run ./cmd/historyreplay` inspecciona sin cambios por defecto. Con `-apply`, reenvía a la cola principal los mensajes válidos seleccionados (`-event-id`), con el contador de intentos reiniciado y `x-carcruds-replays` incrementado, y confirma cada copia antes de retirar el original. Los mensajes fuera del contrato nunca se reprocesan; solo se retiran con `-apply -discard-invalid -output`, que guarda su contenido. Solo admite un broker de loopback, salvo `-allow-remote` explícito.
7. **Idempotencia.** `customer_inbox` (por `eventId`) y la unicidad de `customer_rental_history.reservation_id` conservan una sola entrada por devolución ante duplicados de broker, una caída entre la copia y la confirmación, reprocesos repetidos o eventos distintos de la misma devolución.

### Alternativas evaluadas

| Alternativa | Motivo para no adoptarla sola |
| --- | --- |
| Ampliar los intentos en proceso | Retiene la entrega y el prefetch durante la caída y sigue perdiendo el evento si la caída supera el total |
| Reencolar con `Nack(requeue)` | Reintento inmediato sin espera: ciclo caliente mientras la base está caída |
| Conservar la política y agregar solo alerta y reproceso | Convierte cada demora breve en una intervención manual |
| Plugin de mensajes demorados de RabbitMQ | Dependencia adicional de infraestructura; las colas con TTL y destino de expiración son nativas |
| Cola de espera única con TTL por mensaje | RabbitMQ expira solo por la cabeza de la cola: una espera larga bloquearía a las cortas |

### Consecuencias

- Una caída del almacenamiento de Clientes menor que la política (≈ 9 min) se recupera sola; una mayor queda visible y durable hasta el reproceso.
- El historial puede retrasarse hasta la siguiente espera programada (como máximo 5 min) después de restaurado el almacenamiento.
- Se agregan seis colas durables y una herramienta de operación. Durante un reintento, el orden de los eventos de distintas devoluciones puede variar; el historial no depende del orden.
- Un mensaje inválido retirado con `-discard-invalid` deja de estar en el broker; su contenido queda en el informe local de la herramienta.

### Evidencia

Pruebas unitarias de clasificación, política y encabezados, más `TestRealBrokerHistoryRetryDeadLetterAndReplay` contra RabbitMQ y PostgreSQL reales. Ensayos en el entorno aislado: bloqueo de 5 s, caídas de 10 s y 75 s de la base `customers`, mensajes inválidos, agotamiento con política corta y reproceso, y activación y recuperación de alertas. Resultados en la [auditoría final](../AUDITORIA-FINAL.md#15-correcciones-autorizadas-del-7-de-diciembre).

## 5. Referencias e historial

Material en `clases.zip`: `teoria/04-comunicacion-asincrona.md`, `teoria/06-gateway-lb-discovery.md`, `teoria/07-resiliencia.md` y `practica/clase-4-rabbitmq.md`. [D9](ADR-009-consumo-clinica.md), [D10](ADR-010-resiliencia.md), [D12](ADR-012-balanceo-carga.md).

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.2 | 10 de octubre de 2026 | Actualiza integración administrativa, destino externo y ruta balanceada |
| 0.3 | 14 de octubre de 2026 | Registra implementación propia, evidencia local y pendientes externos |
| 0.4 | 7 de diciembre de 2026 | Reintentos diferidos del historial, cola de fallidos con motivo, alertas y reproceso |
| 0.5 | 9 de diciembre de 2026 | Política vigente de la cola de fallidos del indexador, sin alerta ni reproceso, y versiones vigentes de los contratos propios |


## Revisión de alcance — 11 de octubre de 2026

Se amplía la propuesta sin cambiar las fronteras ni las tecnologías: Gimnasio corresponde al grupo de Pablo y Clínica al hospital de Octi. El gimnasio consume empleados y administra membresías/costos; Empleados incorporará los datos económicos individuales y totales por período, con deduplicación, correcciones y separación por moneda. Uso y gasto se tratan como evidencias distintas.

El flujo del hospital comprende empleados registrados, además del flujo previo de candidatos: información de quién necesita consulta, solicitud de turno desde Empleados y seguimiento de modificaciones/cancelaciones/reprogramaciones administradas por el proveedor. Persistirá la relación entre empleado, necesidad, intención local, turno externo y evidencia de estado, sin interpretar un timeout como ausencia ni repetir comandos sin recuperación acordada.

El alcance de membresías/costos y turnos continúa sin implementar ni acordar con los equipos externos. No se modifica el borrador de lista para inventar contratos económicos o médicos. Consultar INTEGRACIONES, RF-19/HU-23 y RN-21/RN-22 para los acuerdos y verificaciones pendientes. La revisión anterior del registro se conserva en Git.
