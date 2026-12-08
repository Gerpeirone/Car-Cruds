# Reproceso del historial de Clientes

`cmd/historyreplay` inspecciona y reprocesa los `RentalCompleted.v1` que quedaron en `customers.rental-history.failed`. La política del consumidor y las alertas se describen en [ADR-016](../../docs/adr/ADR-016-comunicacion-v2.md#revisión--7-de-diciembre-de-2026-reintentos-diferidos-del-historial).

## Cuándo usarlo

| Alerta o señal | Significado | Acción |
| --- | --- | --- |
| `HistorialReintentosPendientes` | Hay eventos esperando un reintento diferido: el almacenamiento de Clientes falla | Restablecer PostgreSQL de Clientes; el consumidor se recupera solo |
| `HistorialReintentosAgotados` (crítica) | Un evento agotó la política (≈ 9 min) | Restablecer el almacenamiento y reprocesar |
| `HistorialMensajesFallidos` | Hay mensajes en la cola de fallidos | Inspeccionar el motivo y decidir |
| `ConsumidorHistorialDesconectado` | Clientes no tiene sesión con RabbitMQ | Revisar el broker y el servicio |

## Procedimiento

```text
# 1. Inspeccionar: no modifica la cola. Lista eventId, reservationId, motivo, intentos, último error y fecha.
go run ./cmd/historyreplay

# 2. Con el almacenamiento restablecido, reprocesar un evento o todos los válidos.
go run ./cmd/historyreplay -apply -event-id <eventId>[,<eventId>...]
go run ./cmd/historyreplay -apply

# 3. Mensajes fuera del contrato: no se reprocesan. Retirarlos sólo tras revisarlos;
#    el contenido queda en el informe local (permisos 0600).
go run ./cmd/historyreplay -apply -discard-invalid -output tmp/historyreplay-descartados.json
```

| Motivo | Origen | ¿Reprocesable? |
| --- | --- | --- |
| `retries_exhausted` | Falla transitoria más larga que la política | Sí, tras restablecer el almacenamiento |
| `permanent_storage` | Error de datos o integridad (por ejemplo, un cliente inexistente: `23503`) | Sí, después de corregir el dato; si no, vuelve a la cola de fallidos |
| `invalid_contract` | Cuerpo fuera del contrato `RentalCompleted.v1` | No; sólo `-discard-invalid` |
| `legacy` | Apartado por versiones anteriores, sin motivo registrado | Sí, si el cuerpo es válido |

## Garantías

- Cada copia se publica con confirmación del broker antes de retirar el original. Si la ejecución se interrumpe, los mensajes no procesados siguen en la cola de fallidos.
- Antes de mover nada, verifica que exista la cola principal.
- Reprocesar dos veces, o reprocesar un evento ya aplicado, no duplica el historial: `customer_inbox` y la unicidad por `reservation_id` lo impiden.
- Se inspeccionan como máximo `-limit` mensajes (100 por defecto); los no seleccionados vuelven en su orden.
- El broker se toma de `-rabbitmq` (por defecto `127.0.0.1:55672`, de `compose.yaml`) con `RABBITMQ_PASSWORD` de `-env`, o de `HISTORY_REPLAY_AMQP_URL`. Sólo se admite loopback, salvo `-allow-remote` explícito. Nunca imprime credenciales ni contenido de mensajes válidos.
- Para otro proyecto local, usar su `.env` y su puerto: `go run ./cmd/historyreplay -env <ruta>/.env -rabbitmq 127.0.0.1:$(docker port <proyecto>-rabbitmq-1 5672 | cut -d: -f2)`.

Salida: 0 completo, 1 error de broker (lo no procesado se conserva) y 2 configuración inválida.
