# Verificación de concurrencia, consistencia e idempotencia

> **Aclaración — 07/12/2026, posterior a este informe:** la limitación observada (un 503 por deadlock durante la comprobación GiST) **ya no está vigente**. La corrección `cf33f02` serializa, por vehículo, las inserciones en la agenda dentro de la transacción (`pg_advisory_xact_lock` sobre `rental-agenda` + vehículo). La restricción `rental_no_overlap` sigue siendo la autoridad y los demás vehículos no se bloquean entre sí ([ADR-004](adr/ADR-004-consistencia-concurrencia.md#revisión--7-de-diciembre-de-2026-serialización-por-vehículo-de-la-agenda)).
>
> Se volvió a ejecutar `check-consistency.py` sobre la versión actual, con los mismos parámetros (3 rondas y 16 solicitudes): **29/29 PASS**. Las 15 carreras dieron 30 respuestas 201, 51 respuestas 409 y ningún 503 en el primer intento, sin reintentos. El log de PostgreSQL no registró deadlocks. El único 503 corresponde a la caída deliberada de PostgreSQL, recuperada con la misma clave ([evidencia actual](evidence/consistencia-http-postgresql-2026-12-07-cf33f02.json)).
>
> El texto siguiente se conserva como registro de la verificación sobre `c3b50af`.

Fecha: 7 de diciembre de 2026. Backend comprobado: c3b50af. Rama feature/auth-security-improvements.

## Resultado y alcance

La ejecución principal completó **29 verificaciones**, con las cinco carreras repetidas en tres rondas. SQL encontró **cero** solapamientos ocupados, reservas sin agenda, agendas huérfanas, estados inconsistentes, claves duplicadas y vehículos con más de un alquiler activo. También se comprobó directamente el solapamiento entre reservas RESERVED/ACTIVE: cero.

Se utilizaron dos cuentas CUSTOMER distintas, creadas y autenticadas por el backend real. Las reservas personales pasan por el gateway y derivan la identidad de esas sesiones. El token administrativo del laboratorio prepara vehículos y ejecuta el mantenimiento. PostgreSQL es el mismo que usa el backend aislado, sin mocks en estos recorridos HTTP.

**Limitación observada en `c3b50af` (corregida en `cf33f02`, ver la aclaración inicial):** una primera carrera produjo 201 y 503 por un deadlock real durante la comprobación de la exclusión GiST. No hubo pérdida de consistencia: una reserva y una agenda, sin escrituras parciales del intento abortado. El código actual no reintenta automáticamente ese error de PostgreSQL; el consumidor debe reutilizar la misma intención y clave ante un 503. No se promete que todos los perdedores reciban 409 en el primer intento.

Se informó este hallazgo antes de continuar. No se modificaron arquitectura, migraciones, servicios ni reglas de negocio. El verificador conserva respuestas iniciales, consulta SQL y permite reintentos acotados con la misma clave. En la segunda ejecución principal las carreras resolvieron directamente con 201/409 y no requirieron esos reintentos; el 503 de esa ejecución corresponde a la caída de PostgreSQL provocada deliberadamente.

## Pruebas existentes reutilizadas

Se ejecutaron sin modificar las pruebas de repositorio, aplicación y dominio:

```powershell
go test -race -count=1 -v ./services/rentals/adapters/postgres ./services/rentals/application ./services/rentals/domain
```

TEST_RENTALS_DATABASE_URL se configuró privadamente con el PostgreSQL aislado. Resultado: **18 tests principales aprobados**, incluidos **7 tests de PostgreSQL real**, además de sus subtests. Comprenden exclusión concurrente con claves diferentes, 12 solicitudes con la misma clave, liberación del pool antes de validar dependencias, replay durable, mantenimiento, propietario, retiro exclusivo y un solo evento de devolución en outbox. No se duplicaron con nuevos tests Go.

El verificador nuevo agrega evidencia HTTP + SQL y escenarios que faltaban en ese nivel. El detector de carreras de Go comprueba memoria compartida; las garantías de agenda se demuestran con PostgreSQL, no con ese detector.

## Resultados HTTP y registros PostgreSQL

Comando de la ejecución principal:

```powershell
python scripts/check-consistency.py --project cc-startup-audit-20261207 --rounds 3 --requests 16
```

Cada grupo se libera con una barrera de inicio. Los tiempos dependen del planificador; se prueban solicitudes concurrentes, sin afirmar que todas las instrucciones SQL ejecuten en el mismo instante.

| Escenario | HTTP observado | Estado en PostgreSQL antes de limpiar |
| --- | --- | --- |
| Dos usuarios, mismo auto y período, tres rondas | Por ronda: 1×201 y 1×409 VEHICLE_UNAVAILABLE | Una reserva, una agenda y dos respuestas durables |
| 16 solicitudes, mismo auto y período, tres rondas | Por ronda: 1×201 y 15×409 | Una reserva y una agenda; 16 filas de idempotencia, incluidas las negativas |
| Reserva contra mantenimiento, tres rondas | Por ronda: un 201 y un 409 | Una sola ocupación. Ganó la reserva en una ronda y el mantenimiento en dos |
| Cuatro vehículos diferentes, tres rondas | 4×201 por ronda | Cuatro reservas y cuatro agendas |
| Tres períodos adyacentes del mismo auto, tres rondas | 3×201 por ronda | Tres reservas y tres agendas, sin solapamiento [inicio, fin) |
| Repetición con misma clave y JSON reordenado | 201 y 201, respuesta e ID iguales | Una reserva, una agenda y una clave |
| 16 solicitudes concurrentes, misma clave y usuario | 16×201, mismo ID y mismo cuerpo | Una reserva, una agenda y una clave |
| Misma clave con carga diferente | 409 IDEMPOTENCY_KEY_REUSED | No agrega ni modifica la reserva original |
| Misma clave y cargas diferentes concurrentes | Un 201 y un 409 IDEMPOTENCY_KEY_REUSED | Una sola reserva y una clave |
| Mismo texto de clave, dos usuarios y dos autos | 2×201 | Dos claves válidas, separadas por identidad de aplicación/usuario |
| Respuesta perdida después del commit | Cliente sin respuesta; backend 201; reintento 201 igual | Una reserva. Snapshot idéntico antes y después del retry |
| Timeout de recepción después del commit | Timeout del cliente; reintento 201 igual | Una reserva. Se comprobó que el commit precedió al timeout |
| Reinicio de Rentals después de cancelar | Replay 201 RESERVED original | La fila actual sigue CANCELLED: el replay no la recrea |
| Precio rechazado | 409 PRICE_CHANGED | Cero reservas, agendas y eventos; una respuesta negativa durable |
| Solicitud incompleta | 400 INVALID_INPUT | Cero reservas, agendas y claves |
| PostgreSQL detenido y restaurado | 503; retry con la misma clave 201 | Antes del retry: cero filas de negocio y de clave. Después: una reserva, agenda y clave |

En los fallos de red se usa un proxy local que llama al backend real y pierde o demora la respuesta después de recibir el 201. No se reemplaza PostgreSQL ni se simula el resultado del negocio. No se afirma haber matado el proceso en el instante preciso del fsync.

Las reservas rechazadas por negocio pueden guardar una respuesta negativa en rental_idempotency: eso es intencional y no constituye una escritura parcial de reserva. Las fallas técnicas no consumen la clave. Las altas no generan RentalCompleted.v1; ese evento pertenece a la devolución y su atomicidad se verifica en la prueba existente.

## Qué garantiza la consistencia

1. **Agenda única para reservas y mantenimiento.** period se genera con daterange(starts_on, ends_on, '[)'). La restricción rental_no_overlap usa EXCLUDE USING gist (vehicle_id WITH =, period WITH &&) WHERE (occupied). Desde `cf33f02`, antes de insertar se toma además un bloqueo transaccional por vehículo, que ordena las inserciones de un mismo auto y evita los ciclos de deadlock; no es un bloqueo global. PostgreSQL comprueba también transacciones competidoras: espera, rechaza el conflicto o aborta una transacción si detecta un deadlock. No depende de un mutex en memoria ni de consultar disponibilidad antes de insertar.
2. **Transacción local.** ExecuteOnce usa READ COMMITTED, toma pg_advisory_xact_lock sobre el hash de identidad + operación + clave y vuelve a consultar la respuesta bajo ese bloqueo. La PK (app, operation, key) es una defensa adicional. Distintas claves y vehículos no comparten un bloqueo global de aplicación.
3. **Reserva, agenda y respuesta juntas.** Un SAVEPOINT permite revertir los dos INSERT de negocio ante 23P01 y guardar el 409 en la transacción exterior. El éxito confirma la reserva, agenda y respuesta 201 en un solo COMMIT. Ante error técnico, se revierte toda la transacción.
4. **Huella canónica SHA-256.** Cambiar orden o espacios JSON no cambia los valores canónicos. Reutilizar la misma clave con otra huella devuelve 409, sin reemplazar la respuesta guardada.
5. **Transiciones.** SELECT FOR UPDATE y el índice único parcial rental_one_active_vehicle evitan dos alquileres ACTIVE de un vehículo, incluso si el primero está atrasado. Cancelación/devolución liberan agenda; devolución y outbox se confirman juntos.

Clientes y Flota se validan por HTTP antes de abrir la transacción de escritura, sin retener una conexión PostgreSQL. No hay una transacción distribuida: se acepta la ventana entre esas lecturas y el commit, se congela la tarifa consultada y se revalida al cliente en el retiro. La evidencia HTTP usa una instancia de Rentals con múltiples conexiones/transacciones; no constituye una prueba de failover entre varios contenedores de Rentals.

La retención de respuestas es durable, sin purga automática actual. POST repetido devuelve el resultado original; GET consulta el estado actual. No se debe cambiar la clave al recuperar una respuesta incierta.

## Evidencias

- [Respuestas HTTP, registros, restricciones y consultas SQL](evidence/consistencia-http-postgresql-2026-12-07.json).
- [Repetición sobre la versión actual, con la corrección `cf33f02`: 29/29 PASS y ningún 503 en las carreras](evidence/consistencia-http-postgresql-2026-12-07-cf33f02.json).
- [Primera carrera con 503 y snapshot sin escrituras parciales (histórica, `c3b50af`)](evidence/concurrencia-deadlock-2026-12-07.json).
- [Log real de PostgreSQL del deadlock](evidence/postgresql-deadlock-2026-12-07.txt).
- [Tests existentes ejecutados con -race](evidence/rentals-race-2026-12-07.txt).
- [Procedimiento para el examen](DEMO-EXAMEN-CONSISTENCIA.md).

La evidencia JSON omite cookies, contraseñas y tokens. El archivo completo original y los logs locales quedan en output/. Las consultas del verificador se ejecutan dentro de BEGIN READ ONLY; la preparación y limpieza usan las API existentes y solo sus fixtures.

## Preservación

Se reutilizó cc-startup-audit-20261207 con volúmenes y .env propios. La herramienta rechaza cc-own-rentals antes de operar, obtiene puertos desde Docker y verifica etiquetas de proyecto. Solo reinicia PostgreSQL y Rentals del laboratorio. Conserva las cuentas y el historial, cancela sus reservas y desactiva sus vehículos. Los mantenimientos quedan en vehículos de prueba dedicados e inactivos: no hay API de eliminación de esos bloqueos y no se borraron por SQL.

cc-own-rentals mantiene sus contenedores y fechas de inicio. El laboratorio se detuvo al finalizar, sin eliminar contenedores ni volúmenes. Hospital y Gimnasio y la rama main permanecen sin cambios.
