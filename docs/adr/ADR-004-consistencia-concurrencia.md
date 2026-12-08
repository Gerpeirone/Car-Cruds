# ADR-004 — Consistencia y concurrencia

> **Verificación HTTP + PostgreSQL — 07/12/2026:** el [informe de concurrencia e idempotencia](../CONCURRENCIA-CONSISTENCIA-IDEMPOTENCIA.md) registra las pruebas y sus límites. Un conflicto de exclusión 23P01 produce 409; también se observó un deadlock durante la comprobación GiST, que abortó una transacción y se propagó como 503 transitorio. Se conserva la clave para reintentar una respuesta incierta. No se modificaron arquitectura ni implementación para esta auditoría. *Aclaración posterior (07/12/2026):* ese comportamiento correspondía a `c3b50af` y **ya no está vigente**. La serialización por vehículo de `cf33f02` (nota siguiente) lo eliminó, y la repetición del mismo verificador sobre la versión actual dio 29/29 PASS sin ningún 503 en las carreras ([evidencia](../evidence/consistencia-http-postgresql-2026-12-07-cf33f02.json)).

> **Serialización por vehículo — 07/12/2026:** la auditoría final reprodujo una cascada de deadlocks en la comprobación GiST. Con 32 reservas simultáneas, una ronda de cada diez devolvía 503 a todas las solicitudes, incluida la que debía ganar. Alquileres serializa ahora por vehículo las inserciones en la agenda, sin cambiar la restricción ni el contrato HTTP; ver la [revisión](#revisión--7-de-diciembre-de-2026-serialización-por-vehículo-de-la-agenda).

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D4: consistencia y concurrencia |
| Versión documental | 0.4 |
| Fecha | 7 de diciembre de 2026 (serialización por vehículo de la agenda) |
| Estado | Garantías implementadas y probadas en PostgreSQL |
| Hito | Entrega 2 — 23 de octubre de 2026 |

## 1. Contexto

La operación crítica del sistema es la confirmación de una reserva: dos solicitudes válidas que compiten por el mismo auto y período deben producir una sola reserva, y un reintento no debe duplicar ni perder información. El mock de la entrega 1 resuelve esto con un bloqueo en memoria de un solo proceso, lo que no sirve con varias instancias ni sobrevive a un reinicio. [D3](ADR-015-persistencia-v2.md) propone PostgreSQL para Alquileres; esta decisión determina qué garantía concreta se apoya en esa base. Las reglas asociadas son RN-03 a RN-11 de [SPEC.md](../../SPEC.md).

## 2. Decisión

La consistencia crítica se concentra dentro de Alquileres, en transacciones locales de su base. No se utilizan transacciones distribuidas entre servicios.

| Operación | Garantía propuesta |
| --- | --- |
| Confirmar reserva (RN-03, RN-04) | Restricción de exclusión sobre `(vehículo, rango de fechas [inicio, fin))` en la tabla de agenda, para entradas que ocupan agenda (reservas `RESERVED` y `ACTIVE` y bloqueos de mantenimiento). La base rechaza el solapamiento aunque haya varias instancias; el conflicto se traduce en `409 VEHICLE_UNAVAILABLE`. |
| Idempotencia (RN-05) | Clave única `(aplicación, operación, clave)` con huella de la carga. Se inserta en la misma transacción que la reserva y la respuesta; misma clave y huella recuperan la respuesta original, otra huella se rechaza. |
| Intención de publicar (D5) | Registro en la tabla outbox dentro de la misma transacción que el cambio de negocio. Un relay lo entrega al broker y lo marca publicado tras la confirmación del publicador. |
| Retiro exclusivo (RN-08, RN-10) | Índice único parcial que admite como máximo un alquiler `ACTIVE` por vehículo, independiente de la fecha de devolución prevista. |
| Cancelar y devolver (RN-07, RN-09) | Transición condicional (`UPDATE … WHERE estado = 'RESERVED'` / `'ACTIVE'`) y lectura del resultado. Repetir la operación no cambia el estado ni libera la agenda dos veces. |
| Bloqueo por mantenimiento (RN-11) | Misma restricción de exclusión que las reservas: un solapamiento con una reserva o bloqueo existente produce conflicto y no cancela nada. |
| Consumo de eventos (D5) | Registro de mensaje procesado con clave única en la misma transacción que el efecto. La entrega al menos una vez resulta en un efecto una vez. El indexador aplica una actualización solo si la versión es mayor. |
| Empleados: evidencia externa (RN-19) | Clave única por `(empleado, período, origen, identificador de origen)` y comparación de versión o fecha de origen para no retroceder un resultado más reciente. |

El rango se interpreta semiabierto, de modo que dos períodos que comparten solo su frontera no se solapan, tal como define SPEC.

Las validaciones de Clientes (habilitación) y Flota (tarifa) son lecturas HTTP previas a la transacción. Pueden quedar desactualizadas entre la lectura y la escritura; esa ventana se acepta y se compensa volviendo a validar la habilitación en el retiro y congelando el precio de la lectura autoritativa al confirmar.

### Fallas parciales

| Falla | Resultado |
| --- | --- |
| La instancia cae antes de confirmar la transacción | No hay reserva ni respuesta guardada; el reintento con la misma clave la crea una sola vez. |
| Cae después de confirmar y antes de responder | El reintento con la misma clave devuelve la respuesta original. |
| El broker no está disponible | La reserva queda confirmada y el evento permanece pendiente en outbox. |
| El relay publica y cae antes de marcar el registro | El evento se publica de nuevo; el consumidor lo descarta por idempotencia. |

## 3. Alternativas consideradas

| Alternativa | Evaluación |
| --- | --- |
| Verificar solapamiento en la aplicación y luego insertar | Admite una carrera entre la lectura y la escritura; no protege con varias instancias. |
| Bloqueo en memoria o mutex como en el mock | Válido para un proceso; falla con dos instancias y se pierde al reiniciar. |
| `SELECT … FOR UPDATE` sobre una fila del vehículo o bloqueo consultivo | Garantiza serialización, pero depende de que toda ruta de escritura lo respete; la restricción de exclusión protege a nivel de datos. Queda como alternativa si la restricción no resultara viable. |
| Nivel de aislamiento serializable | Funciona, con reintentos por conflictos de serialización y un costo mayor en lecturas; no se elige sin mediciones. |
| Bloqueo distribuido con Redis | No es durable ni transaccional respecto de la base; agrega una dependencia y modos de falla. |
| Control optimista con versión por vehículo | Serializa reservas de fechas independientes del mismo auto sin necesidad. |

## 4. Consecuencias y validación

Se acepta la dependencia de una característica concreta de PostgreSQL (restricciones de exclusión sobre rangos); un cambio de motor reabriría esta decisión. La restricción no reemplaza las validaciones de negocio ni la clasificación de errores. Flota utiliza un outbox embebido acotado, según D3.

Validar contra una base real y no un mock:
- N solicitudes concurrentes válidas por el mismo vehículo y período producen una sola reserva y N−1 conflictos, también con dos instancias del servicio.
- Reiniciar el servicio y la base conserva reservas y respuestas idempotentes.
- Repetir confirmación, cancelación y devolución no duplica efectos.
- Mensajes duplicados y fuera de orden no duplican historial ni retroceden el índice.
- La prueba de integración usa una dependencia real, según el enunciado 2.11.

## Avance de implementación — 14 de octubre de 2026

La agenda utiliza exclusión de rangos, el retiro un índice único parcial y la idempotencia un registro durable con huella/respuesta. El flujo real produjo una ganadora 201 y un conflicto 409 ante dos reservas concurrentes; cancelación, retiro y devolución fueron repetibles. La devolución COMPLETED y RentalCompleted se guardan en una transacción: no se emite un evento de reserva sin consumidor. Clientes escribe inbox e historial juntos. Una reserva completada sobrevivió al reinicio. La evidencia externa de Empleados sigue pendiente; la tabla describe su garantía requerida, sin atribuir una implementación clínica. Ver [evidencia](../ESTADO-IMPLEMENTACION.md).

## Revisión — 7 de diciembre de 2026: serialización por vehículo de la agenda

**Problema.** Varias inserciones simultáneas sobre el mismo vehículo y período esperaban mutuamente al verificar `rental_no_overlap` y formaban ciclos de deadlock. PostgreSQL los resuelve de a uno por cada `deadlock_timeout` (1 s). Con decenas de competidores, la cola superaba el plazo de 5 s del handler y todas las solicitudes, incluida la ganadora, se cancelaban como `DEPENDENCY_UNAVAILABLE`/503. No había duplicación ni pérdida: la restricción seguía siendo la autoridad. Pero un conflicto de negocio se informaba como indisponibilidad y una reserva legítima podía rechazarse en un pico de demanda. Diagnóstico: duraciones en escalera de 1 s, `deadlock detected` cada segundo en PostgreSQL y trazas Jaeger con Clientes y Flota en unos 2 ms.

**Decisión.** Antes de insertar en `rental_agenda`, tanto en reservas como en mantenimiento, la transacción toma `pg_advisory_xact_lock(hashtextextended('rental-agenda\n' || vehicleId, 0))`. Mantenimiento usa ahora una transacción explícita. Consecuencias:

- **Alcance:** un vehículo. Las reservas de vehículos distintos no comparten el bloqueo; dos vehículos solo coinciden ante una colisión del hash de 64 bits, que serializaría sin afectar la corrección.
- **Duración:** hasta el commit o el rollback de una transacción que solo inserta reserva, agenda y respuesta idempotente. La validación remota de Clientes y Flota ocurre antes de abrirla (revisión del 15 de octubre).
- **Orden de bloqueos:** primero la clave de idempotencia y después el vehículo, siempre en ese orden. Cada transacción toma una sola clave y un solo vehículo, sin ciclos posibles entre bloqueos consultivos. Las transiciones (cancelar, devolver) no toman el bloqueo y no esperan a una inserción.
- **Restricción:** sigue siendo la autoridad. El siguiente competidor ve la fila confirmada y recibe 23P01 → 409 `VEHICLE_UNAVAILABLE` de inmediato.

**Alternativas.** Reintentar 40P01 en la aplicación conserva la espera de 1 s por ciclo. Reducir `deadlock_timeout` es una configuración global del servidor compartido. `SELECT … FOR UPDATE` de una fila de vehículo exige una tabla de vehículos que Alquileres no posee (D1). `SERIALIZABLE` agrega aborts y reintentos en todas las operaciones.

**Evidencia.**

| Prueba | Resultado |
| --- | --- |
| `TestRealPostgresManyConcurrentReservationsResolveAsConflicts` (20 rondas de 32) | Antes: falló 3 de 3. Después: pasó 3 de 3 |
| `TestRealPostgresAgendaLockIsPerVehicle` | Con el bloqueo de un vehículo tomado, otro vehículo reserva sin esperar y el bloqueado continúa al liberarse. Una mutación con clave global hace fallar la prueba |
| HTTP por gateway, 10 rondas de 32 | Antes: 64 respuestas 503 en 640. Después: 0 en 960 |
| Logs de PostgreSQL | Sin deadlocks desde el arranque del servicio corregido |

Detalle en la [auditoría final](../AUDITORIA-FINAL.md).

## 5. Referencias e historial

### Revisión del 15 de octubre de 2026

La validación HTTP se ejecuta ahora después de una consulta breve de idempotencia y antes de abrir la transacción. La escritura vuelve a consultar la clave bajo bloqueo; se conservan respuesta original, huella, exclusión y atomicidad de agenda/reserva/respuesta. Se añaden regresiones de misma clave concurrente y de validación con el único recurso del pool disponible. La evidencia de ejecución se distingue de los antecedentes en [REVISION-E2-2026-10-15](../REVISION-E2-2026-10-15.md). No se introduce una transacción distribuida ni se modifica el contrato HTTP.

Material en `clases.zip`: `teoria/02-datos-en-microservicios.md`, `teoria/04-comunicacion-asincrona.md` y `practica/clase-6-concurrencia-go.md`. [D3](ADR-015-persistencia-v2.md), [D5](ADR-016-comunicacion-v2.md), [D10](ADR-010-resiliencia.md).

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.1 | 11 de octubre de 2026 | Primera propuesta de garantías de consistencia y concurrencia |
| 0.3 | 14 de octubre de 2026 | Implementación propia, evidencia local y pendientes registrados |
| 0.4 | 7 de diciembre de 2026 | Serialización por vehículo de las inserciones en la agenda |
