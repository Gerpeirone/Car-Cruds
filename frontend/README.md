# Frontend de Car-Cruds

Interfaz React, TypeScript y Vite para catálogo, alquileres personales y panel /operador. Las operaciones se comunican con los microservicios mediante el API Gateway. Conserva el diseño del panel y las secciones de Resumen, Flota, Clientes, Reservas, Mantenimiento, Personal, Hospital y Gimnasio.

## Puesta en marcha del sistema completo

Desde la raíz del repositorio:

```powershell
go run ./cmd/localup
```

El [procedimiento principal](../README.md#ejecución-local) prepara el entorno y construye e inicia frontend, backend, bases, mensajería, búsqueda, Grafana, Prometheus y Jaeger. No requiere Node instalado en el host. Abrir [http://127.0.0.1:8081](http://127.0.0.1:8081), o la dirección que muestre el comando si se configuraron otros puertos.

NGINX sirve la SPA y sus enlaces directos, reenvía /v1/* al gateway y bloquea /internal/*. El navegador no se conecta directamente a bases ni microservicios. Para reutilizar una instancia conservar su nombre de proyecto, archivos adicionales, .env y volúmenes. Los parámetros -project y -override y la prueba aislada se describen en [PUESTA-EN-MARCHA](../docs/PUESTA-EN-MARCHA.md).

## Registro, inicio y cierre de sesión

En /registro se ingresan nombre, apellido, DNI, teléfono, correo, contraseña y su confirmación. El backend valida identidad y políticas de seguridad, rechaza correo o DNI duplicados y asigna el rol CUSTOMER (client en la API). El registro correcto devuelve la sesión iniciada.

En /iniciar-sesion se ingresa con correo y contraseña. Las cookies de sesión son HttpOnly, Secure y SameSite Strict; no se copia ninguna credencial técnica a la interfaz ni se guardan tokens en localStorage. Usar HTTP solo en loopback para pruebas y HTTPS fuera de localhost.

ADMIN y EMPLOYEE abren /operador mediante su sesión existente. CUSTOMER accede al catálogo, su perfil y sus propios alquileres. El cierre de sesión se realiza desde la interfaz. Un recurso ajeno o una sesión vencida se resuelve según los permisos y respuestas del backend.

No hay contraseñas administrativas predeterminadas ni un acceso público alternativo mediante tokens. Los roles privilegiados los asigna un administrador mediante Personal → Cuentas y roles. La preparación inicial de un administrador está sujeta al procedimiento del equipo descrito en [seguridad y autenticación](../docs/SEGURIDAD-AUTENTICACION.md). Cambiar un rol requiere renovar la sesión o volver a ingresar para obtener el JWT actualizado.

## Permisos y navegación

| Operación | CUSTOMER | EMPLOYEE | ADMIN |
| --- | --- | --- | --- |
| Catálogo, disponibilidad y alquileres propios | Sí | Sí | Sí |
| Reservar y cancelar una reserva propia | Sí | Sí | Sí |
| Panel operativo y consulta de flota | Sin acceso | Sí | Sí |
| Clientes, reservas operativas, retiro, devolución y mantenimiento | Sin acceso | Sí | Sí |
| Registrar o modificar vehículos | Sin acceso | Sin acceso | Sí |
| Personal, cuentas y roles, Hospital y Gimnasio | Sin acceso | Sin acceso | Sí |

El menú y las tarjetas se adaptan al rol. Los servicios verifican también las llamadas directas a la API. Las operaciones personales siempre se limitan al propietario, incluso para ADMIN y EMPLOYEE.

Catálogo y ficha permiten búsqueda, filtros, ordenamiento, paginación y consulta de disponibilidad. Mis alquileres lista las reservas propias y permite abrir su detalle y cancelarlas cuando el estado lo admite. El empleado registra retiro y devolución desde la ficha operativa. Clientes conserva nombre, estado activo/inactivo y versión optimista.

Las operaciones pendientes preservan su referencia idempotente y cuerpo para recuperar respuestas inciertas; las de reserva y mantenimiento se aíslan por cuenta autenticada. Fechas, estado, precio, disponibilidad y concurrencia siguen siendo autoridad del backend.

Hospital y Gimnasio conservan sus contratos, adaptadores y reglas de empleados activos. La interfaz distingue evidencia confirmada, negativa y pendiente. Una falla del proveedor no se presenta como una confirmación ni se inventan costos. La validación real del Hospital continúa dependiendo de URL, clave y pacientes autorizados.

## Desarrollo con Vite

Requiere Node **24.11.1** y el conjunto completo iniciado. Desde frontend/:

```powershell
npm ci
npm run dev
```

Abrir [http://127.0.0.1:5173](http://127.0.0.1:5173). Vite reenvía /v1/* al gateway en http://127.0.0.1:8080. Si el backend usa otro puerto, ajustar el proxy de desarrollo al entorno. No copiar .env dentro del frontend ni definir secretos en variables VITE_*.

Para comprobar tipos, generar el build y revisarlo localmente:

```powershell
npm run build
npm run preview
```

Preview escucha en http://127.0.0.1:4173 y usa el mismo gateway de desarrollo. La ejecución Docker del sistema completo sigue siendo el procedimiento de referencia.

## Pruebas

Desde frontend/, npm test ejecuta la suite ordinaria con respuestas controladas y npm run build comprueba TypeScript y genera dist/. La CI usa npm ci, npm test y npm run build.

Las pruebas optativas usan exclusivamente loopback y fixtures propios del entorno de pruebas. Reciben correo y contraseña de una cuenta personal por variables de proceso. Los tokens administrativos de aplicación solo preparan fixtures mediante la API técnica y no forman parte del acceso del usuario.

| Prueba | Variables necesarias |
| --- | --- |
| src/live.test.tsx | FRONTEND_LIVE_TEST=true, FRONTEND_TEST_BASE_URL, FRONTEND_TEST_EMAIL, FRONTEND_TEST_PASSWORD, FRONTEND_TEST_CLIENT_TOKEN y FRONTEND_TEST_ADMIN_TOKEN |
| src/operator/operator.live.test.tsx | OPERATOR_LIVE_TEST=true, OPERATOR_TEST_BASE_URL, OPERATOR_TEST_EMAIL, OPERATOR_TEST_PASSWORD y OPERATOR_TEST_TOKEN |

No guardar valores en Git. Usar cuentas y datos ficticios de una instancia aislada. Las pruebas conservan la historia y desactivan sus vehículos de prueba. Los scripts de navegador en scripts/ui-review/audit.mjs y roles.mjs verifican los recorridos y permisos de los tres roles con Chrome y servicios reales; sus contraseñas se reciben mediante TEST_ADMIN_PASSWORD, TEST_EMPLOYEE_PASSWORD y TEST_CUSTOMER_PASSWORD.

## Estructura y documentación

AccountPortal.tsx gestiona la sesión personal; App.tsx, catálogo y alquileres propios; operator/, el panel; api.ts, transporte y errores; domain.ts, reglas de presentación y operaciones pendientes. Los estilos, tipografías locales e ilustraciones existentes se conservan.

- [Alcance y reglas](../SPEC.md).
- [Auditoría frontend/backend](../docs/AUDITORIA-FRONTEND-BACKEND.md).
- [Seguridad y autenticación](../docs/SEGURIDAD-AUTENTICACION.md).
- [Panel del operador](../docs/PANEL-OPERADOR.md).
- [Arquitectura](../docs/ARCHITECTURE.md).
- [Despliegue público](../docs/DESPLIEGUE.md).
