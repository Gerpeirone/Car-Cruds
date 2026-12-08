# Demostración para el examen final

> **Actualización — 07/12/2026:** este procedimiento corresponde a la versión actual, con la serialización por vehículo de `cf33f02`. En esa versión las carreras responden directamente 201 y 409; el 503 transitorio por deadlock que se observó en `c3b50af` ya no aparece (29/29 PASS y ningún 503 en 81 respuestas de carrera, [evidencia](evidence/consistencia-http-postgresql-2026-12-07-cf33f02.json)). El único 503 esperado en la demostración es el de la caída deliberada de PostgreSQL.

Objetivo: mostrar que la decisión de reserva la protege PostgreSQL y que un reintento no duplica el negocio. Duración orientativa: 5–8 minutos con el laboratorio ya iniciado. No usar cc-own-rentals.

## Preparación, antes del examen

En una copia limpia, con Go 1.26.1, Python 3.10+ y Docker local con Compose:

```powershell
git clone -b feature/auth-security-improvements https://github.com/Gerpeirone/Car-Cruds.git Car-Cruds-examen
Set-Location Car-Cruds-examen
go run ./cmd/localup -project cc-startup-audit-examen -override compose.isolated.yaml
```

Elegir un nombre de proyecto nuevo si ese laboratorio ya existe en otra carpeta. Para reutilizarlo, conservar la misma carpeta, .env y volúmenes. El procedimiento asigna puertos libres y no usa los de la instancia habitual. La prueba obtiene su gateway y credencial técnica de preparación desde Docker; no hay que copiar contraseñas a los comandos ni al informe.

## 1. Explicar la garantía

Mostrar [la restricción y las transacciones](../services/rentals/adapters/postgres/repository.go) y la [migración](../services/rentals/adapters/postgres/migrations/001.sql):

- La disponibilidad es informativa. La decisión final la toma EXCLUDE USING gist sobre vehículo y período [inicio, fin) en la agenda compartida.
- Reserva, agenda y respuesta idempotente se confirman juntas. Un SAVEPOINT revierte una reserva rechazada sin dejarla huérfana.
- Clave + identidad + operación, huella y advisory lock impiden duplicar una misma intención.
- Desde `cf33f02`, un bloqueo transaccional **por vehículo** ordena las inserciones en la agenda de un mismo auto y evita los ciclos de deadlock entre comprobaciones GiST. No es un bloqueo global: autos distintos se reservan en paralelo, y la restricción sigue decidiendo.

## 2. Ejecutar la demostración

```powershell
python scripts/check-consistency.py --project cc-startup-audit-examen --rounds 1 --requests 8 --pause-before-cleanup --output output/demo-consistency.json
```

La herramienta crea dos CUSTOMER distintos y vehículos ficticios nuevos. Al principio imprime RUN y un prefijo proof-...-. No seguir hasta terminar todos los escenarios. Con el conjunto sano deben verse:

| Caso | Respuestas finales esperadas | Filas reserva/agenda/clave |
| --- | --- | --- |
| Dos usuarios, mismo auto/período | Una 201 y una 409 | 1/1/2 |
| Ocho solicitudes, mismo auto/período | Una 201 y siete 409 | 1/1/8 |
| Reserva contra mantenimiento | Una 201 y una 409 | Una ocupación; gana uno solo |
| Cuatro autos distintos | Cuatro 201 | 4/4/4 |
| Tres períodos adyacentes | Tres 201 | 3/3/3 |
| Ocho solicitudes con la misma clave | Ocho 201 con un ID único | 1/1/1 |
| Misma clave con otros datos | 409 IDEMPOTENCY_KEY_REUSED | Sin otra reserva |
| Respuesta perdida o timeout | Fallo de recepción y replay 201 original | 1/1/1 |

También se demuestran rechazo sin filas de negocio, clave separada por usuario, reinicio de Rentals, caída/restauración del PostgreSQL aislado y replay durable después de cancelar.

Con la versión actual no se espera un 503 en las carreras. Si apareciera, indicaría una regresión o una dependencia caída, y debe investigarse. Registro histórico (`c3b50af`, anterior a `cf33f02`): podía aparecer un 503 transitorio en una carrera. La salida y el JSON conservan el primer resultado y los reintentos con la misma clave; no presentarlo como un 409 inicial ni como una reserva perdida. Hay un [deadlock real documentado](evidence/concurrencia-deadlock-2026-12-07.json): PostgreSQL abortó un intento y mantuvo una sola reserva. No se garantiza que toda petición responda negocio en el primer intento.

## 3. Mostrar los datos en otra terminal

Cuando la herramienta pause, no presionar Enter todavía. Copiar el prefijo RUN, abrir otra terminal en la misma carpeta y ejecutar:

```powershell
$prefix = 'proof-REEMPLAZAR_POR_RUN-'
Get-Content -Raw docs/SQL-DEMO-CONSISTENCIA.sql | docker exec -i cc-startup-audit-examen-postgres-1 psql -X -U postgres -d rentals -v "audit_prefix=$prefix"
```

El [archivo SQL](SQL-DEMO-CONSISTENCIA.sql) solo lee. Muestra aislamiento, restricciones, reservas, agenda y respuestas guardadas de esa ejecución. Los tres contadores finales deben ser cero: solapamientos, claves duplicadas y estados inconsistentes.

Señalar una carrera y sus registros: un solo ganador, una agenda y varios resultados de idempotencia. Mostrar también los períodos adyacentes y sus tres reservas. Que las respuestas negativas tengan una fila de idempotencia es correcto; no debe existir una reserva parcial para ellas.

En el caso de replay tras cancelar, explicar que el POST conserva su respuesta original RESERVED, mientras la fila actual queda CANCELLED. El replay no cambia la fila: GET es la consulta de estado actual.

## 4. Terminar y conservar la evidencia

Volver a la primera terminal y presionar Enter. Se cancelan únicamente las reservas de la prueba y se desactivan sus vehículos; se conservan historia, claves, usuarios y mantenimientos de vehículos de prueba. Se vuelve a consultar la consistencia y se guarda output/demo-consistency.json. La limpieza no elimina volúmenes ni bases.

Para detener exclusivamente este laboratorio:

```powershell
docker compose -p cc-startup-audit-examen -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f compose.isolated.yaml stop
```

No usar down -v ni ejecutar la herramienta contra la instancia habitual. No se necesitan cambios en Hospital o Gimnasio.

La variante de una ronda y ocho solicitudes se ensayó con 19 verificaciones aprobadas, incluida la pausa y continuación; la ejecución principal de tres rondas y 16 solicitudes está en [el informe](CONCURRENCIA-CONSISTENCIA-IDEMPOTENCIA.md).
