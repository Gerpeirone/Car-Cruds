# Puesta en marcha completa y comprobación aislada

Revisión: 7 de diciembre de 2026. Rama feature/auth-security-improvements.

## Procedimiento único

Desde la raíz del repositorio, con Go 1.26.1, Docker iniciado y Compose 2.24.4 o posterior:

```powershell
go run ./cmd/localup
```

El comando reutiliza devsetup para crear .env únicamente si no existe. Ejecuta Compose con compose.yaml, compose.frontend.yaml y compose.observability.yaml, valida la configuración sin imprimir secretos, construye las aplicaciones e inicia el conjunto con --wait. Informa los puertos reales de frontend, gateway, Grafana, Prometheus y Jaeger. Los requisitos, direcciones predeterminadas y acceso están en [el README](../README.md#ejecución-local).

Incluye PostgreSQL, MongoDB, Redis, RabbitMQ, Solr, Clientes, Flota con dos réplicas, balanceador, Alquileres, Empleados, indexador, gateway, frontend, Prometheus, Grafana y Jaeger. rabbit-init es una preparación de permisos de una sola ejecución. Los procesos sin healthcheck se verifican adicionalmente mediante HTTP en el ensayo.

El proyecto predeterminado es car-cruds. -project selecciona otro nombre y -override agrega un archivo Compose después de los tres obligatorios; el argumento se puede repetir para conservar varias superposiciones de una instalación existente. -wait-timeout cambia los 300 segundos predeterminados de espera de servicios.

El comando nunca ejecuta down, rm, prune ni operaciones sobre volúmenes. Repetirlo conserva .env y los datos, aunque Compose puede recrear aplicaciones cuando cambian sus imágenes. El proyecto y los archivos adicionales deben coincidir con los de la instalación que se quiera reutilizar. Un puerto ocupado requiere elegir otro puerto o una superposición; no se detienen instancias ajenas.

## Inicialización y observabilidad

devsetup ya genera GRAFANA_ADMIN_PASSWORD junto con las claves JWT y las credenciales locales. No fue necesario cambiar ese generador. localup incorpora la superposición de observabilidad al procedimiento de arranque y verifica que sus variables requeridas estén presentes.

Un .env anterior se conserva sin reemplazar ni rotar valores. Si no tiene una variable requerida, Compose falla con un mensaje de configuración. Completar únicamente las variables faltantes de .env.example conforme al procedimiento de ese entorno; no regenerar contraseñas de bases existentes. devsetup -add-jwt sigue disponible para un .env anterior sin claves JWT.

Grafana recibe la contraseña mediante el entorno, aprovisiona la fuente Prometheus y carga sus tableros desde infra/grafana. Prometheus lee la credencial de servicio desde un archivo efímero interno y consulta los siete procesos instrumentados. Jaeger recibe las trazas por la red interna de Docker. No se publican secretos en archivos de configuración versionados ni se entregan al frontend.

Los scripts de despliegue público y sus contratos con Caddy se conservan. El arranque local usa localup, sin modificar instalaciones de Azure ni configurar proveedores externos.

## Reproducción de una instalación aislada

Usar una copia nueva del repositorio, sin .env ni node_modules. Elegir un nombre de proyecto que no exista y ejecutar:

```powershell
go run ./cmd/localup -project cc-startup-audit-20261207 -override compose.isolated.yaml -wait-timeout 600
```

[compose.isolated.yaml](../compose.isolated.yaml) reemplaza los puertos publicados por puertos libres asignados por Docker, siempre en 127.0.0.1. Conserva los puertos internos de la aplicación. Todos los volúmenes y la red usan el prefijo del proyecto elegido. No usa volúmenes external ni nombres compartidos. Los puertos pueden cambiar si se recrea un contenedor; consultar las direcciones mostradas por localup.

Para comprobar adicionalmente una construcción sin capas reutilizadas y consultar el estado:

```powershell
docker compose -p cc-startup-audit-20261207 -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f compose.isolated.yaml build --pull --no-cache
go run ./cmd/localup -project cc-startup-audit-20261207 -override compose.isolated.yaml -wait-timeout 600
docker compose -p cc-startup-audit-20261207 -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f compose.isolated.yaml ps
```

--no-cache reconstruye las capas de las imágenes. No elimina la caché global de Docker ni la caché de compilación de los montajes BuildKit. El ensayo no vació esas cachés compartidas.

Para detener solamente esa instancia, conservando sus contenedores y datos:

```powershell
docker compose -p cc-startup-audit-20261207 -f compose.yaml -f compose.frontend.yaml -f compose.observability.yaml -f compose.isolated.yaml stop
```

## Resultados del ensayo del 07/12/2026

Se exportaron los archivos fuente versionados y el nuevo comando a tmp/startup-clean-20261207, sin .env, node_modules, binarios ni datos del entorno actual. Se utilizó cc-startup-audit-20261207, con red y seis volúmenes nuevos. La primera ejecución usó una superposición temporal con los mismos puertos dinámicos de compose.isolated.yaml; también se ejecutó el procedimiento con el archivo versionado.

| Comprobación | Resultado |
| --- | --- |
| Arranque completo desde copia sin configuración | Aprobado; .env generado automáticamente y servicios iniciados |
| Construcción Docker Compose --pull --no-cache | Aprobada para las ocho imágenes de aplicación; sin bloqueo de Docker Hub |
| Repetición de localup | Aprobada; mismo hash de .env y cuenta registrada conservada en PostgreSQL |
| Frontend en navegador Chrome | Registro 201, sesión después de recargar, cierre de sesión, nuevo ingreso y catálogo aprobados |
| Permisos desde el navegador | CUSTOMER rechazado en /operador y GET /v1/admin/accounts con 403 |
| Prometheus | Siete targets, siete saludables |
| Grafana | API de salud con database=ok; fuente Prometheus y tableros aprovisionados |
| Jaeger | Interfaz HTTP 200 y API /api/v3/services con los servicios instrumentados |
| Smoke con historial | Aprobado: 79 solicitudes, eventos e historial persistido; fixtures propios desactivados |
| Go | go test ./... y go vet ./... aprobados; los tests optativos sin dependencias configuradas conservan sus omisiones |
| Argumentos inválidos de localup | Código de salida distinto de cero antes del arranque |
| Protección de cc-own-rentals | Mismos identificadores y fechas de inicio de todos sus contenedores antes y después |
| Hospital y Gimnasio | Sin cambios en servicios, contratos, adaptadores ni configuración |
| compose.demo.yaml del checkout de main | Conservado íntegramente, sin versionar |

En este host Windows se usó GODEBUG=goindex=0 como ajuste local del índice Go, sin modificar la configuración global ni el código de aplicación. El recorrido de navegador y el smoke se ejecutaron contra la instancia aislada, no contra cc-own-rentals.

La instancia aislada se detuvo al finalizar y conserva sus contenedores, volúmenes, datos y configuración local para inspección. cc-own-rentals permanece funcionando en http://localhost:64592. No se ejecutaron cambios en main.

La evidencia resumida se encuentra en [puesta-en-marcha-2026-12-07.json](evidence/puesta-en-marcha-2026-12-07.json). Los logs locales, sin credenciales, están en output/startup-*.log y no se versionan. El flujo con proveedor real del Hospital mantiene sus pendientes anteriores; este ensayo no acredita una conexión externa nueva.

## Análisis de compose.demo.yaml

El archivo sin versionar del checkout local de main contiene únicamente:

```yaml
services:
  rabbitmq:
    ports: !reset []
```

Es una superposición opcional: al agregarla explícitamente con -f, elimina la publicación del puerto de RabbitMQ hacia el host y conserva el acceso interno rabbitmq:5672 para los microservicios. Puede evitar un conflicto de puerto o impedir el acceso al broker desde herramientas del host.

No es necesario para el procedimiento estándar. No incorpora datos de demostración, contraseñas, tokens, rutas privadas ni otra información sensible. No se carga automáticamente con ese nombre. Herramientas técnicas que se conectan al puerto de RabbitMQ del host no funcionarán con esa publicación eliminada.

No se eliminó ni se agregó a Git. Su hash SHA-256 se mantuvo en 6f54366d70399149c3330d46a000194c74911f167d7f054c5b19a81ce52950cb.
