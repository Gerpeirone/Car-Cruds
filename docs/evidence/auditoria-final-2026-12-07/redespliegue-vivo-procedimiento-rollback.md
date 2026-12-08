# Redespliegue de Alquileres y Clientes en cc-own-rentals: procedimiento y rollback

Preparado el 7 de diciembre de 2026, antes del redespliegue.

## Alcance

- Se recrean sólo `cc-own-rentals-rentals-1` y `cc-own-rentals-customers-1`, con `--no-deps`. No se tocan otros contenedores, puertos publicados, volúmenes ni el `.env`.
- Prometheus recarga `infra/prometheus/alerts.yml` con SIGHUP, sin reiniciarse ni perder datos. Grafana toma `infra/grafana/dashboards/car-cruds.json` por aprovisionamiento.
- No hay migraciones de base de datos. RabbitMQ recibe seis colas nuevas `customers.rental-history.retry.*`; la cola principal y la de fallidos se declaran con los mismos argumentos que hoy.

## Estado previo registrado

- Imágenes etiquetadas: `cc-own-rentals-rentals:rollback-c3b50af` (sha256:67c281fe…) y `cc-own-rentals-customers:rollback-c3b50af` (sha256:81ea3af5…).
- Archivos de configuración del proyecto: `compose.yaml`, `compose.frontend.yaml`, `compose.observability.yaml` y `tmp/update-c3b50af.yaml`.
- Instantánea de datos (id y md5 por fila) en `tmp/redeploy/before/`.
- DLQ `customers.rental-history.failed`: 0 mensajes. Cola principal con un consumidor.

## Despliegue

```bash
F="-p cc-own-rentals -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f tmp/update-<rev>.yaml"
docker compose $F build rentals customers
docker compose $F up -d --no-deps --no-build --wait rentals customers
docker exec cc-own-rentals-prometheus-1 promtool check rules /etc/prometheus/alerts.yml
docker kill -s HUP cc-own-rentals-prometheus-1
```

## Rollback (si falla cualquier verificación posterior)

```bash
docker tag cc-own-rentals-rentals:rollback-c3b50af cc-own-rentals-rentals:latest
docker tag cc-own-rentals-customers:rollback-c3b50af cc-own-rentals-customers:latest
docker compose -p cc-own-rentals -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f tmp/update-c3b50af.yaml up -d --no-deps --no-build --wait rentals customers
git show c3b50af:infra/prometheus/alerts.yml > infra/prometheus/alerts.yml
git show c3b50af:infra/grafana/dashboards/car-cruds.json > infra/grafana/dashboards/car-cruds.json
docker kill -s HUP cc-own-rentals-prometheus-1
```

- Las colas `customers.rental-history.retry.*` pueden quedar. Un mensaje en espera vuelve a la cola principal al vencer su TTL y la versión anterior lo procesa; con el inbox no hay duplicados.
- Si quedaran mensajes con motivo en la cola de fallidos, se conservan y se pueden reprocesar con la versión nueva más adelante.
- No hay datos que revertir: no cambia el esquema y los registros nuevos son compatibles con la versión anterior.
