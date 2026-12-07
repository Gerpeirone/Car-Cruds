# Verificación de auditoría por gateway

Herramienta local utilizada en la [auditoría final](../../docs/AUDITORIA-FINAL.md). Ejecuta escenarios reales exclusivamente a través de un gateway de loopback y consulta PostgreSQL en modo de sólo lectura. No imprime ni guarda credenciales, cookies ni JWT.

```powershell
go build -o tmp/audit-final/auditcheck.exe ./cmd/auditcheck
./tmp/audit-final/auditcheck.exe -gateway http://127.0.0.1:64591 -postgres 127.0.0.1:59100 -rabbitmq 127.0.0.1:<puerto AMQP> `
  -scenarios security,concurrency,idempotency,history,duplicates -rounds 5 -output tmp/audit-final/live.json
```

La configuración se lee de `.env` (`-env`), como en `cmd/smoke`. `-postgres` y `-rabbitmq` construyen las direcciones con `*_DB_PASSWORD` y `RABBITMQ_PASSWORD`; también se aceptan `SMOKE_CUSTOMERS_DATABASE_URL`, `SMOKE_RENTALS_DATABASE_URL` y `AUDIT_AMQP_URL`. Sólo se admiten direcciones de loopback. El puerto AMQP se obtiene con `docker port <proyecto>-rabbitmq-1 5672`, porque cambia al reiniciar el contenedor.

| Escenario | Comprobación | Efecto sobre el entorno |
| --- | --- | --- |
| `security` | Sin credencial, credenciales y JWT inválidos, vencidos, alterados o firmados con otra clave; permisos por rol; ownership; origen cruzado; rotación y revocación de refresh | Registra cuatro cuentas; los roles employee/admin asignados se restablecen a client al finalizar, salvo el último administrador del entorno |
| `concurrency` | Carreras de `-requests` reservas por ronda (`-rounds`), vehículos distintos y reserva contra mantenimiento | Crea vehículos y reservas propias; las libera y desactiva |
| `idempotency` | `-same-key` solicitudes simultáneas con una clave, repetición, otra carga, otra cuenta, cancelación y validaciones | Ídem |
| `history` | Retiro y devolución repetida; outbox publicado, inbox y una sola entrada de historial | Ídem |
| `duplicates` | Reentrega del mismo `RentalCompleted.v1` y de otro `eventId` para la misma devolución | Publica en el broker local sólo eventos de su propia devolución |
| `freshness` | Altas, modificaciones y bajas en paralelo con lectores de fondo; visibilidad en búsqueda en menos de 5 s | Crea y desactiva vehículos propios |
| `outbox-recovery` | Devolución con RabbitMQ detenido y publicación posterior | Detiene RabbitMQ; exige `-project cc-final-audit-*` y lo reinicia siempre |
| `consumer-stall` | Bloqueo de 5 s de `customer_inbox` mientras llega el evento | Bloquea una tabla; exige proyecto aislado |
| `load` | Carga cerrada con clasificación de cada 503 por código, mensaje e instancia | Exige proyecto aislado |

Los escenarios que detienen dependencias, bloquean tablas o generan sobrecarga se rechazan fuera de un proyecto `cc-final-audit-*`. En Git Bash, definir `MSYS_NO_PATHCONV=1` antes de pasar rutas como `-load-path /v1/...`, porque la conversión automática las transforma en rutas de Windows. Código de salida: 0 sin fallas, 1 con alguna comprobación fallida y 2 ante configuración inválida.
