# Corrección: selección de clientes y visibilidad de reservas administrativas

Fecha: 11 de diciembre de 2026. Rama `fix/reservas-administrativas-clientes`, creada desde `main` (`e108fb8`). La rama no fue publicada ni integrada; su incorporación queda sujeta a la revisión del equipo mediante pull request.

## 1. Selección de clientes en la reserva del operador

### Causa comprobada

- El formulario `Reservar para un conductor` (`frontend/src/operator/Booking.tsx`) cargaba `GET /v1/customers` sin parámetros, es decir, únicamente la primera página.
- Clientes (`services/customers/data/postgres.go`) devuelve 50 perfiles por página ordenados por `id`. Los clientes registrados mediante el flujo público reciben un UUID aleatorio, de modo que un perfil nuevo puede ordenarse después de los primeros 50 y no aparecer en las sugerencias.
- La API no ofrecía búsqueda ni filtro por estado. Las sugerencias incluían perfiles inactivos, que luego se rechazaban con `CUSTOMER_NOT_ELIGIBLE`.

### Solución

- `GET /v1/customers` admite dos parámetros opcionales y compatibles con los consumidores existentes: `q`, que busca por parte del identificador o del nombre sin distinguir mayúsculas, con hasta 100 caracteres y con `%` y `_` tratados como texto; y `active=true`, que limita la respuesta a perfiles activos. Los parámetros desconocidos o repetidos producen 400. El orden, el tamaño de página y la forma de la respuesta no cambian. El contrato pasa a la versión 0.5.0.
- El formulario de reserva consulta `/v1/customers?active=true&q=…` mientras se escribe, con una espera de 250 ms. Muestra el cliente seleccionado con su nombre e identificador y no consulta disponibilidad si el texto no coincide con el `CustomerID` de un cliente activo sugerido. La reserva se envía siempre con el identificador.
- La pantalla `Clientes` incorpora la búsqueda por nombre o identificador sobre la lista paginada.

## 2. Visibilidad de reservas administrativas para el cliente

### Causa comprobada

1. El panel del operador se autentica con la sesión personal (cookie JWT) del integrante del personal. `platform.VerifyAccess` construye el principal con `App = AccountID = CustomerID = subject`; por lo tanto, la `App` de un administrador es el UUID de su propia cuenta.
2. `application.Service.prepare` guarda `OwnerApp: actor.App`. Una reserva creada desde el panel queda con `owner_app = <UUID del administrador>` y `customer_id = <UUID del cliente>`. El `CustomerID` es correcto.
3. Para una cuenta personal, `domain.Actor.CanRead` exigía `AccountID == CustomerID` **y** `App == OwnerApp`, y `ListScope` filtraba con `owner_app = <cuenta>`. La `App` del cliente es su propio UUID, distinto del UUID del administrador: la consulta por código respondía 404 `NOT_FOUND` y el listado de Mis alquileres omitía la reserva.

La prueba `TestAdministrativeReservationVisibleToItsDriver` reproduce el defecto: con la regla anterior falla con `404 NOT_FOUND` en `GET /v1/me/reservations/{id}`, y con la corrección se aprueba.

### Solución

La regla de lectura se concentra en `domain.Scope`, que usan la consulta por código (`CanRead`), la cancelación (`Transition` invoca `CanRead`) y el filtro SQL del listado. Así, la consulta y el listado no pueden divergir.

| Credencial | Alcance de lectura |
| --- | --- |
| Cuenta personal (JWT, cualquier rol en `/v1/me/…`; `client` también en `/v1/reservations`) | Reservas cuyo `customer_id` es la propia cuenta, creadas por ella o en su nombre por la empresa: sesión de personal, credencial `operador` o servicio `car-cruds`. Se **excluyen** las creadas por una aplicación cliente de terceros. |
| Aplicación cliente de terceros (credencial estática de rol `client`, hoy `cliente-demo`) | Sin cambios: solo las reservas que creó, para su `CustomerID` configurado. |
| `admin`, `employee`, `service` sin ámbito personal | Sin cambios: cualquier reserva, con `customerId` obligatorio en el listado. |

- **Aislamiento entre aplicaciones.** La lista de aplicaciones de terceros se obtiene de la misma tabla que define las credenciales estáticas (`platform.ClientApplications`). No se configura a mano y una nueva credencial de rol `client` queda excluida automáticamente.
- **Clientes ajenos.** El conductor sigue derivándose de la credencial validada. Un `customerId` ajeno produce 403 y una reserva de otro conductor se responde como inexistente (404).
- **Sin cambios de datos.** No hay migraciones ni se reescribe `owner_app`. La columna conserva quién creó cada reserva, y las reservas administrativas creadas antes de la corrección se vuelven visibles con la regla nueva.
- **Operaciones.** El cliente puede consultar, listar y cancelar mientras la reserva esté `RESERVED`, igual que con sus propias reservas, porque el botón de cancelación de Mis alquileres usa la misma regla. El retiro y la devolución continúan reservados al personal. La idempotencia de creación sigue delimitada por la aplicación autenticada.
- El contrato de Alquileres pasa a la versión 0.3.1 sin cambios de esquema.

## 3. Archivos modificados

| Archivo | Cambio |
| --- | --- |
| `services/rentals/domain/model.go` | `Scope`, `Scope.Includes`, `Actor.ClientApps`; `CanRead` y `ListScope` con una sola regla |
| `services/rentals/application/service.go` | `Repository.List` recibe `domain.Scope` |
| `services/rentals/adapters/postgres/repository.go` | Filtro SQL equivalente a `Scope.Includes` (`owner_app <> ALL(...)`, nunca `NULL`) |
| `services/rentals/adapters/httpapi/handler.go` | Completa `ClientApps` para actores con ámbito personal |
| `internal/platform/http.go` | Tabla única de credenciales estáticas y `ClientApplications()`; `TokensFromEnv` conserva los mismos principales |
| `services/customers/business/service.go`, `data/postgres.go`, `presentation/http.go` | `CustomerQuery` con `q` y `active` |
| `frontend/src/operator/Booking.tsx` | Búsqueda en el servidor de clientes activos y validación del `CustomerID` elegido |
| `frontend/src/operator/Customers.tsx` | Búsqueda por nombre o identificador |
| `docs/contracts/customers-openapi.json`, `docs/contracts/rentals-openapi.json`, `docs/contracts/README.md`, `services/*/README.md` | Documentación de los cambios |

Pruebas agregadas o adaptadas: `services/rentals/domain/model_test.go`, `services/rentals/adapters/httpapi/admin_reservation_regression_test.go`, `list_regression_test.go`, `handler_test.go`, `services/rentals/adapters/postgres/list_integration_test.go`, `services/customers/presentation/http_test.go`, `services/customers/data/postgres_integration_test.go`, `services/customers/business/service_test.go`, `internal/platform/http_test.go` y `frontend/src/operator/Booking.test.tsx`.

## 4. Pruebas ejecutadas

Ejecutadas el 11 de diciembre de 2026 en la estación local, sin usar el entorno `cc-own-rentals`:

- `go vet ./...`: aprobado.
- `go test -count=1 ./...` con `TEST_DATABASE_URL` apuntando a un PostgreSQL 17 descartable (contenedor `carcruds-fix-test-pg`, iniciado con `--rm` y detenido al finalizar): todos los paquetes aprobados. Las integraciones de Alquileres y Clientes se ejecutaron sobre PostgreSQL real, en esquemas aislados:
  - `TestRealPostgresDriverAccountSeesAdministrativeReservations`: sesión de personal, credencial `operador` y servicio visibles para el conductor; aplicación de terceros y otro conductor excluidos; paginación, orden, `ExceptApps` vacío y múltiple; `owner_app` no se modifica.
  - `TestRealPostgresCustomerSearchFindsDriversBeyondFirstPage`: con 63 perfiles, el cliente nuevo queda fuera de la primera página, como en el defecto, y se encuentra por nombre o identificador; el filtro de activos y los comodines literales funcionan.
  - Las pruebas previas de listado, cancelación, concurrencia e idempotencia siguen aprobadas.
- Pruebas HTTP y de dominio: regresión del 404, lectura por código, listado, cancelación, otro conductor (404/403), aislamiento de `cliente-demo`, ámbito personal del personal, retiro reservado al personal y validación de parámetros de Clientes.
- Frontend: `tsc --noEmit` aprobado; `vite build` aprobado con salida en un directorio temporal; Vitest con 90 casos aprobados y 2 pruebas optativas omitidas (`live`), que no se presentan como ejecutadas.
- Contratos: `scripts/check-api-docs.py` aprobado (53 operaciones, 290 ejemplos) y `go test ./docs` aprobado.

No se ejecutaron pruebas contra el entorno Docker en funcionamiento ni contra Azure.

## 5. Actualización segura del entorno local

Componentes afectados: `rentals`, `customers` y `web`. `gateway`, `fleet`, `employees` e `indexer` comparten `internal/platform`, pero el cambio en ese paquete conserva el comportamiento y no requiere reconstruirlos. No hay migraciones ni cambios de variables de entorno.

El entorno `cc-own-rentals` fue iniciado desde `C:\Users\darko\OneDrive\Escritorio\arqui-soft\auth-security-improvements`, con `compose.yaml`, `compose.frontend.yaml`, `compose.observability.yaml` y los archivos `tmp/update-*.yaml`. Por eso se construyen las imágenes desde esta rama y se recrean solo los tres servicios con la configuración original. **Requiere autorización previa; no se ejecutó.**

```powershell
# 0. Respaldo de las imágenes actuales para volver atrás.
docker tag cc-own-rentals-rentals:latest   cc-own-rentals-rentals:pre-fix
docker tag cc-own-rentals-customers:latest cc-own-rentals-customers:pre-fix
docker tag cc-own-rentals-web:latest       cc-own-rentals-web:pre-fix

# 1. Construir desde la rama de corrección (no detiene contenedores).
cd C:\Users\darko\OneDrive\Escritorio\arqui-soft\Car-Cruds-Actualizado
$rev = git rev-parse HEAD
docker build -f infra/Dockerfile --build-arg SERVICE=rentals   --label org.opencontainers.image.revision=$rev -t cc-own-rentals-rentals:latest .
docker build -f infra/Dockerfile --build-arg SERVICE=customers --label org.opencontainers.image.revision=$rev -t cc-own-rentals-customers:latest .
docker build -f frontend/Dockerfile --label org.opencontainers.image.revision=$rev -t cc-own-rentals-web:latest frontend

# 2. Recrear solo esos servicios con la configuración en uso, sin reconstruir
#    ni tocar dependencias, volúmenes ni el resto de los servicios.
cd C:\Users\darko\OneDrive\Escritorio\arqui-soft\auth-security-improvements
#    Ensayo previo: debe listar solo rentals, customers y web.
docker compose -p cc-own-rentals -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f tmp/update-7cc7d6a.yaml up -d --no-deps --no-build --dry-run rentals customers web
docker compose -p cc-own-rentals -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f tmp/update-7cc7d6a.yaml up -d --no-deps --no-build rentals customers
docker compose -p cc-own-rentals -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f tmp/update-c3b50af.yaml up -d --no-deps --no-build web

# 3. Verificar.
docker compose -p cc-own-rentals ps rentals customers web
docker volume ls --filter name=cc-own-rentals
```

- `--no-deps` evita recrear PostgreSQL, RabbitMQ y los demás servicios. `--no-build` usa las imágenes recién etiquetadas. No se usa `down` ni `-v`, y el volumen `cc-own-rentals_postgres-data` se conserva.
- Las etiquetas `org.opencontainers.image.revision` de los archivos `tmp/update-*.yaml` identifican revisiones anteriores en los contenedores. La revisión real de la imagen queda en la etiqueta aplicada por `docker build`.
- Comprobación funcional: con una sesión de administrador, crear una reserva para un cliente recién registrado y buscarlo por nombre en el formulario; con la sesión de ese cliente, verla en Mis alquileres y por su código. Con otra cuenta de cliente, el código debe responder 404.
- Reversión: volver a etiquetar las imágenes `:pre-fix` como `:latest` y repetir el paso 2.

### Ejecución del 11 de diciembre de 2026

Se ejecutó con autorización y únicamente sobre `rentals`, `customers` y `web`. RabbitMQ, Redis, MongoDB, Solr, Grafana, Prometheus, Jaeger, PostgreSQL y los demás servicios no se recrearon. No se usó `down`, se conservaron los seis volúmenes `cc-own-rentals_*` y no se modificaron los archivos Compose ni Azure.

- **Respaldo previo.** Se etiquetaron las imágenes `:pre-fix` (`rentals` `1923c71bead9`, `customers` `2834737e393e`, `web` `cbf6638a0061`). Se generaron `pg_dumpall` y `pg_dump -Fc` de `customers`, `rentals` y `employees`, verificados con `pg_restore -l`, en `tmp/backups/pre-fix-<fecha>/` (fuera de Git).
- **Configuración.** Las variables de entorno y los puertos que genera la configuración Compose coincidieron con los de los contenedores en ejecución. El ensayo con `--dry-run` listó solo los tres contenedores.
- **Imágenes nuevas** (revisión `ea088d5`): `rentals` `ea36cf8770fb`, `customers` `330cef3bd77c`, `web` `a29be4d80335`. Los 17 contenedores quedaron `healthy` y no hubo errores en los registros de los tres servicios actualizados.
- **Recorrido de punta a punta** por `web` (`127.0.0.1:64592`): **19/19 comprobaciones aprobadas.** Incluyó el registro de un cliente nuevo, que no figuraba en la primera página sin búsqueda; su búsqueda por nombre y por parte del `CustomerID` con la sesión JWT de un administrador; la reserva administrativa (201); y su visualización en Mis alquileres y por código desde la cuenta del cliente. También comprobó el rechazo a otro cliente (404 por código, listado sin la reserva, 403 con `customerId` ajeno, 404 al cancelar), el retiro reservado al personal (403), la vista administrativa sin cambios y la cancelación por el cliente (200 `CANCELLED`).
- **Datos.** Las 117 reservas previas conservan exactamente `id`, `owner_app`, `customer_id` y `status`: el hash es igual antes y después. Se agregaron solo los datos de prueba: seis cuentas `e2e-*@example.test` (dos ejecuciones, porque la primera se interrumpió al imprimir en la consola) con rol `client`, ya que las cuentas promovidas a admin para la prueba se restablecieron, y la reserva `c8f7a5f1-d6a2-4435-a582-96b02fb6c264`, cancelada.
