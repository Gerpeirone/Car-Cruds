# Autenticación y demostración

## Implementación

El registro anterior aceptaba duplicados con 202, omitía DNI y teléfono y exigía un login posterior. Ahora valida todos los campos, persiste primero la cuenta y devuelve 201 con sesión autenticada. PostgreSQL garantiza correo y DNI únicos incluso ante concurrencia. Los duplicados reciben 409 con el campo identificado.

Clientes conserva las capas HTTP, negocio y repositorio. Las contraseñas usan Argon2id con sal aleatoria. Se requieren 8 caracteres, mayúscula, minúscula, número y símbolo, hasta 1024 bytes. La confirmación debe coincidir exactamente. El correo se normaliza a minúsculas, los nombres se recortan y el teléfono elimina separadores.

## Flujo de sesión

1. El navegador envía registro o login al gateway. Clientes valida datos o compara el hash.
2. Clientes crea un refresh aleatorio de 256 bits y guarda solamente su SHA-256 y vencimiento en PostgreSQL.
3. Firma un JWT Ed25519 con sub, role, iat, exp, iss y aud. Su duración inicial es 15 minutos.
4. Envía cookies HttpOnly, Secure y SameSite Strict. La cookie __Host-carcruds-access usa ruta /. La cookie __Secure-carcruds-refresh usa /v1/auth/.
5. Gateway y microservicios verifican algoritmo, firma, claims, emisor, audiencia y vencimiento con la clave pública. La identidad del contexto procede del token verificado.
6. Ante un 401, el frontend comparte una única renovación entre solicitudes simultáneas y repite la operación. Una renovación fallida termina el acceso.
7. POST /v1/auth/refresh reemplaza el digest atómicamente y conserva el vencimiento absoluto original. Un refresh ya utilizado recibe 401.
8. POST /v1/auth/logout revoca el refresh y elimina ambas cookies.

GET /v1/auth/me devuelve el perfil. El navegador conserva el perfil en memoria. El gateway reenvía el refresh exclusivamente a las operaciones de autenticación y elimina los headers de identidad enviados por clientes.

CrossOriginProtection de Go, SameSite Strict y escrituras JSON protegen las operaciones con cookies. Las escrituras de otro origen reciben 403. Frontend y API comparten origen. Las respuestas carecen de habilitación CORS para otros orígenes.

Se conserva el límite de 8 intentos por correo cada 10 minutos y 60 intentos globales por minuto, con dos verificaciones Argon2id simultáneas. Los errores de login tienen el mismo mensaje para correo desconocido y contraseña incorrecta.

## Roles, vehículos y alquileres

El registro público asigna client. Un campo role enviado por el cliente recibe 400. Los roles employee y admin se asignan por administración de base de datos según el procedimiento del equipo.

POST /v1/vehicles admite admin y service. Flota verifica permisos también en solicitudes directas y guarda el autor desde el principal autenticado. Conserva MongoDB, outbox, RabbitMQ, Redis y Solr. Las nuevas altas requieren patente argentina única y año entre 1900 y el año actual más uno. El índice sparse único permite conservar vehículos históricos sin patente. Las actualizaciones conservan los campos históricos omitidos y la patente registrada es inmutable.

Se validan kilometraje no negativo, tarifa positiva en centavos de ARS, plazas entre 1 y 9, categorías y transmisiones permitidas, combustible y longitud de textos. La pantalla /flota/alta reutiliza VehicleEditor y bloquea clientes.

Toda cuenta activa puede reservar inmediatamente después del registro, con independencia de su rol. Clientes crea el perfil de reserva en la misma transacción del alta y completa perfiles de cuentas anteriores mediante migración. El retiro revalida el estado activo del cliente. El frontend consulta ese perfil y utiliza /cuenta y /v1/me/reservations para operaciones propias. Las credenciales de aplicación existentes siguen disponibles para integraciones y herramientas.

## Ejecución y variables

Desde la raíz, ejecutar los siguientes comandos con Go 1.26 y Docker Compose.

~~~powershell
go run ./cmd/devsetup
docker compose -f compose.yaml -f compose.deploy.yaml up -d --build --wait
~~~

Definir PUBLIC_HOST con el dominio HTTPS antes del despliegue. Para Caddy local se puede usar localhost. La superposición compose.frontend.yaml publica HTTP local y requiere un navegador que acepte cookies Secure en localhost. La demostración reproducible utiliza HTTPS.

Si .env ya existe y carece de claves JWT, ejecutar una vez go run ./cmd/devsetup -add-jwt. El generador conserva los valores anteriores.

- JWT_SIGNING_SEED contiene 32 bytes aleatorios en hexadecimal y pertenece exclusivamente a Clientes.
- JWT_PUBLIC_KEY contiene la clave pública Ed25519 hexadecimal distribuida a los servicios.
- JWT_ACCESS_TTL inicia en 15m y admite entre 1s y 1h.
- CUSTOMER_SESSION_TTL inicia en 12h y admite entre 1m y 168h.

Las migraciones de Clientes se ejecutan automáticamente bajo bloqueo transaccional.

## Defensa

1. Abrir /registro y mostrar validaciones por campo, fortaleza y visibilidad de contraseña.
2. Crear una cuenta con correo y DNI nuevos. Mostrar 201 y llegada automática a /panel.
3. Mostrar perfil y cookies HttpOnly desde las herramientas del navegador. Inspeccionar los claims del JWT.
4. Repetir correo o DNI y comprobar 409 sin modificar la cuenta original.
5. Cerrar sesión, intentar una contraseña incorrecta y luego ingresar correctamente.
6. Abrir /flota/alta con cliente y mostrar acceso denegado.
7. Ingresar con una cuenta cuyo rol administrativo asignó el equipo. Registrar un vehículo y repetir patente para comprobar 409.
8. Reiniciar Clientes con JWT_ACCESS_TTL=10s para demostrar vencimiento, renovación y repetición de la consulta.
9. Cerrar sesión y comprobar 401 al reutilizar el refresh anterior.
10. Mostrar pruebas, logs y car_cruds_http_requests_total filtrada por rutas de autenticación y estados 200, 201, 401, 403 y 429.

## Límites operativos

El access JWT emitido mantiene validez hasta exp después de revocar el refresh. Un cambio de rol toma efecto al emitir el siguiente JWT. El cierre de sesión elimina las cookies y bloquea renovaciones. El límite de intentos reside en la instancia de Clientes y necesita almacenamiento compartido si se agregan réplicas.

Las cuentas históricas conservan sus hashes y pueden ingresar sin DNI o teléfono. El equipo debe completar esos datos. Las sesiones anteriores requieren login nuevamente. El modelo vigente carece de carga de archivos de vehículos.

La creación de cuenta y su sesión son operaciones persistentes consecutivas. Si falla la sesión después del alta, la cuenta puede iniciar sesión con login. La asignación de roles y los cambios del estado activo/inactivo requieren intervención administrativa verificable.

## Archivos principales

- internal/platform/jwt.go, account.go y http.go.
- services/customers/business/accounts.go, data/accounts.go y presentation/accounts.go.
- services/customers/data/migrations/003_identity.sql.
- cmd/customers, cmd/gateway y cmd/fleet.
- services/fleet/model.go, service.go, mongo.go y http.go.
- frontend/src/AccountPortal.tsx, api.ts, App.tsx y operator/Vehicles.tsx.
- compose.yaml, cmd/devsetup y contratos OpenAPI de Clientes y Flota.

## Evidencia del 5 de diciembre de 2026

- Suite Go general aprobada con PostgreSQL real para Clientes, Empleados y Alquileres y MongoDB real. Al activar Solr desde Windows se observó un timeout de conectividad. Se volvió a ejecutar Flota dentro de la red Docker.
- Flota en Linux con MongoDB, Redis y Solr reales completó 29 pruebas de nivel superior. La prueba de presión de Redis quedó omitida por requerir una instancia desechable dedicada distinta de Redis funcional.
- Frontend completó 67 pruebas unitarias. Las dos pruebas optativas de integración se ejecutaron después por separado y ambas aprobaron. Cubren reservas, recuperación de respuesta, cancelación y operación administrativa con servicios reales.
- Chrome sobre HTTPS aprobó registro, sesión automática, duplicado, contraseña incorrecta, login, cookies seguras, catálogo y ficha, perfil, recarga, nueva pestaña, autorización, renovación y cierre de sesión.
- La ampliación del recorrido Chrome asignó employee a una cuenta ficticia exclusivamente en PostgreSQL del laboratorio. Registró un vehículo desde el formulario, comprobó patente duplicada y verificó indexación real por RabbitMQ y Solr.
- El build TypeScript y Vite completó correctamente.
- El verificador OpenAPI aprobó 45 operaciones y 262 ejemplos.
- Todos los servicios de Compose quedaron saludables en el laboratorio.

La construcción estándar de los servicios Go en Docker encontró un timeout DNS al descargar módulos desde proxy.golang.org. Para verificar ejecución se compilaron los binarios Linux con el Go instalado y se usó una superposición temporal de imágenes basada en el runtime local existente. La superposición y sus binarios permanecen ignorados en tmp. El frontend se construyó con su Dockerfile original. Se verificó la configuración estándar de Compose, mientras que una construcción limpia de backend con descarga dentro de Docker queda condicionada a resolver el DNS del entorno.

El recorrido reproducible está en scripts/ui-review/accounts.mjs. Requiere instalar scripts/ui-review, definir BROWSER con Chrome y ACCOUNT_TEST_URL con el origen HTTPS de loopback. ACCOUNT_TEST_POSTGRES_CONTAINER habilita la ampliación de rol y alta de vehículos exclusivamente contra el contenedor PostgreSQL del laboratorio. Ese modo modifica la cuenta ficticia recién creada.

## Alquiler propio para cualquier rol

La ampliación permite reservar con client, employee y admin. El botón Alquilar y el enlace Mis alquileres están disponibles para las sesiones personales. La navegación administrativa incorpora acceso al catálogo personal.

El gateway conserva la validación JWT y enruta /v1/me/reservations a Alquileres. El servicio obtiene AccountID únicamente de la verificación JWT y restringe estas operaciones al propietario incluso cuando es administrador. El frontend omite customerId en la creación y el listado. Un identificador ajeno recibe 403 o 404 según la operación. Las operaciones administrativas conservan sus rutas y roles anteriores.

La migración 004_account_rentals.sql completa perfiles de cuentas existentes sin sobrescribir los anteriores. La migración 006 conserva la columna histórica retirada sin consumo por la aplicación. El alta crea cuenta y perfil en una única transacción. La reserva personal comprueba cuenta activa, fechas, precio y disponibilidad. El retiro revalida el estado activo del cliente. Se conservan la clave idempotente, la exclusión transaccional de períodos superpuestos y la publicación de eventos.

La prueba scripts/ui-review/own-rentals.mjs crea cuentas ficticias y verifica alquiler real para los tres roles, listado propio, rechazo del visitante, suplantación de identidad, acceso ajeno, idempotencia, superposición y permisos administrativos. Requiere un origen HTTPS de loopback y ACCOUNT_TEST_POSTGRES_CONTAINER del laboratorio aislado.

### Verificación de alquiler propio

Se verificaron 71 pruebas unitarias del frontend y las 2 integraciones optativas existentes con servicios reales. La suite Go aprobó con PostgreSQL real para Clientes y Alquileres, incluidas las pruebas de concurrencia e idempotencia. Las pruebas agregadas cubren alcance propio para client, employee y admin y creación de perfil al registrar la cuenta.

Chrome sobre HTTPS aprobó el recorrido de alquiler para los tres roles, rechazo de visitantes, identidad obtenida del JWT, listado propio, suplantación de customerId, lectura y cancelación ajenas, reintento idempotente y períodos superpuestos. El recorrido existente de autenticación y vehículos también aprobó. El build TypeScript/Vite y 49 operaciones OpenAPI con 275 ejemplos aprobaron.

Se usó un laboratorio Docker aislado con puertos dinámicos porque los puertos del laboratorio anterior estaban ocupados. Los binarios Linux se compilaron localmente usando la superposición temporal ya documentada. El bloqueo de perfiles administrativamente inactivos continúa vigente y se revalida al retirar el vehículo.

### Archivos de esta ampliación

- cmd/gateway/main.go
- docs/API.md
- docs/SEGURIDAD-AUTENTICACION.md
- docs/contracts/customers-openapi.json
- docs/contracts/rentals-openapi.json
- frontend/src/AccountPortal.tsx
- frontend/src/App.test.tsx
- frontend/src/App.tsx
- frontend/src/account.session.test.tsx
- frontend/src/live.test.tsx
- frontend/src/operator/OperatorApp.tsx
- internal/platform/http.go
- internal/platform/jwt.go
- scripts/ui-review/accounts.mjs
- scripts/ui-review/own-rentals.mjs
- services/customers/business/service.go
- services/customers/data/accounts.go
- services/customers/data/accounts_test.go
- services/customers/data/migrations/004_account_rentals.sql
- services/customers/data/postgres.go
- services/customers/presentation/http.go
- services/rentals/adapters/dependencies/http.go
- services/rentals/adapters/httpapi/handler.go
- services/rentals/application/service.go
- services/rentals/application/service_test.go
- services/rentals/domain/model.go
- services/rentals/domain/model_test.go

## Sesión unificada y permisos del panel

El acceso público utiliza correo y contraseña. /acceso redirige a /iniciar-sesion.
ADMIN y EMPLOYEE ingresan a /operador con la sesión personal existente.
El menú y las tarjetas conservan el diseño del panel y se ajustan al rol.

| Capacidad | ADMIN | EMPLOYEE | CUSTOMER |
| --- | --- | --- | --- |
| Alquileres personales mediante /v1/me/reservations | Sí | Sí | Sí |
| Panel de operaciones, clientes, reservas, retiro, devolución y mantenimiento | Sí | Sí | Sin acceso |
| Consulta de flota | Sí | Sí | Catálogo |
| Alta y modificación de vehículos, reindexación | Sí | Sin acceso | Sin acceso |
| Personal, Hospital y Gimnasio | Sí | Sin acceso | Sin acceso |

Los servicios aplican estas autorizaciones también a las solicitudes directas.
Las rutas personales mantienen el alcance de la cuenta incluso para administradores
y empleados. El retiro revalida el estado activo del cliente.
Cerrar sesión revoca el refresh y elimina las cookies mediante /v1/auth/logout.
Las credenciales de aplicación continúan disponibles en el backend para integraciones
y pruebas técnicas. El frontend utiliza exclusivamente la sesión personal.
