# Auditoría frontend y backend de Car-Cruds

> **Cambio de alcance — 06/12/2026:** se retiró la gestión de licencias por decisión explícita del responsable. La matriz refleja perfiles y estado activo/inactivo. [Implementación y nuevas pruebas](RETIRADA-LICENCIAS.md); [evidencia actual](evidence/retirada-licencias-2026-12-06.json). Los JSON anteriores conservan sus observaciones históricas y no describen la regla vigente de habilitación.

## Estado de la revisión final

La corrección de esta revisión se registró en daf9604.

**Auditoría abierta.** Quedan tres recorridos del Hospital implementados en código
cuya validación completa requiere el proveedor real. La revisión conserva la
evidencia de 6b2c349 y comprueba las brechas pendientes mediante
[la evidencia de cierre](evidence/auditoria-cierre-2026-12-06.json).

| Indicador | Cantidad |
| --- | --- |
| Operaciones HTTP auditadas | 53 |
| Recorridos de negocio humanos inventariados | 26 |
| Recorridos completos y verificados | 23 |
| Recorridos corregidos desde el inicio de la auditoría | 10 |
| Recorridos corregidos en esta revisión | 1 |
| Recorridos implementados con validación externa pendiente | 3 |

Cada recorrido agrupa una función de usuario que puede utilizar varias operaciones
HTTP. La matriz de 53 operaciones continúa más adelante. Las diez correcciones
incluyen las realizadas en 0fe7c5a y la continuidad por usuario de esta revisión.

| ID | Funcionalidad | Estado final | Corregida durante la auditoría | Evidencia |
| --- | --- | --- | --- | --- |
| F01 | Registro de cuenta | Completa y verificada | No | B01 |
| F02 | Ingreso, renovación y cierre de sesión | Completa y verificada | No | B01, account.session.test.tsx |
| F03 | Autorización por roles y rechazo de API directa | Completa y verificada | No | roles.mjs y R04/R07 |
| F04 | Catálogo y ficha de vehículos | Completa y verificada | No | B02/B06 |
| F05 | Búsqueda, filtros, ordenamiento y paginación | Completa y verificada | No | B06 |
| F06 | Disponibilidad y cotización | Completa y verificada | No | B04, roles.mjs |
| F07 | Creación de reserva propia para los tres roles | Completa y verificada | No | roles.mjs |
| F08 | Listado y consulta de alquileres propios | Completa y verificada | Sí | roles.mjs, live.test.tsx |
| F09 | Cancelación de reservas propias | Completa y verificada | No | roles.mjs |
| F10 | Reserva operativa para un conductor | Completa y verificada | Sí | B04 |
| F11 | Consulta operativa por cliente y código | Completa y verificada | Sí | B04 |
| F12 | Entrega de vehículo | Completa y verificada | No | B04, roles.mjs |
| F13 | Devolución de vehículo | Completa y verificada | No | B04, roles.mjs |
| F14 | Alta, edición y baja lógica de flota | Completa y verificada | Sí | B02/B11 y prueba de compatibilidad histórica |
| F15 | Alta, consulta y paginación de clientes | Completa y verificada | Sí | B03 y pruebas de PostgreSQL |
| F16 | Actualización de perfil y estado | Completa y verificada | Sí | B03 y control optimista en PostgreSQL |
| F17 | Programación y consulta de mantenimiento | Completa y verificada | Sí | B05 y R02/R05 |
| F18 | Recuperación idempotente y continuidad por usuario | Completa y verificada | Sí | B04/B05 y R01/R02/R03/R05 |
| F19 | Alta, consulta, modificación y baja de empleados | Completa y verificada | No | B08/B11 y PostgreSQL real de Empleados |
| F20 | Administración de cuentas y roles | Completa y verificada | Sí | B07 y protección del último ADMIN |
| F21 | Vinculación e intención local de turno | Completa y verificada | Sí | B09 |
| F22 | Envío, confirmación y conciliación con Hospital | Pendiente de prueba con proveedor | No | Pendiente de URL, clave y paciente autorizado |
| F23 | Catálogo real de médicos | Pendiente de prueba con proveedor | No | Pendiente de conexión autorizada al Hospital |
| F24 | Facturación real del Hospital | Pendiente de prueba con proveedor | No | Pendiente de conexión autorizada al Hospital |
| F25 | Informe clínico y seguimiento local | Completa y verificada | No | B09 y pruebas de adaptador/PostgreSQL |
| F26 | Informe, evidencia e historial de Gimnasio | Completa y verificada | No | B10 y R06 con callback HTTP y PostgreSQL reales |

### Corrección de continuidad de operaciones

Las claves de reservas operativas y mantenimiento en sessionStorage incluyen el
identificador de la cuenta autenticada. Una nueva sesión de otro operador
conserva las referencias originales y utiliza su propio espacio de recuperación.
El operador original recupera el mismo identificador persistido al volver a
ingresar. Los permisos y la identidad continúan siendo verificados por el backend.

Las referencias de versiones anteriores sin usuario se mantienen disponibles
para revisión de reservas o agenda desde la web. Se retiran de la pestaña
únicamente tras una acción explícita de revisión. Una referencia que ya pertenece
a la cuenta tiene prioridad sobre esas referencias anteriores.

### Verificaciones nuevas

| Evidencia | Resultado |
| --- | --- |
| R01 | EMPLOYEE genera una reserva con respuesta perdida. ADMIN ingresa en la misma pestaña y conserva la referencia del otro usuario sin recuperarla |
| R02 | ADMIN genera un mantenimiento con respuesta perdida. EMPLOYEE ingresa sin apropiarse de esa recuperación |
| R03 | EMPLOYEE vuelve a ingresar, recupera el mismo ID de reserva y la cancela desde la web |
| R04 | Siete operaciones de API administrativa devuelven 403 para EMPLOYEE |
| R05 | ADMIN recupera el mismo ID de mantenimiento y consulta la agenda persistida |
| R06 | El contrato del Gimnasio recibe dos versiones por HTTP. ADMIN consulta el historial real y lo conserva tras recargar. La repetición no vuelve a aplicar gastos y ADMIN recibe 403 al intentar actuar como emisor |
| R07 | CUSTOMER recibe acceso denegado en el panel y 403 en siete operaciones de gestión por API. Mantiene consulta de sus alquileres propios |
| R08 | Seis llamadas directas de EMPLOYEE y CUSTOMER con X-Role, X-User-Id, X-Customer-Id y X-Forwarded-User administrativos falsificados recibieron 403. La sesión conservó su identidad real |

R06 utiliza un emisor de laboratorio con la credencial técnica del contrato
existente y PostgreSQL real. El navegador ADMIN recibe los datos desde el Gateway.
Esta prueba comprueba la recepción, persistencia y visualización locales del
intercambio. La operación conjunta contra el sistema externo del equipo Gimnasio
conserva la evidencia histórica y requiere coordinación externa para repetirla.

Se aprobaron 20 pruebas seleccionadas del operador, que incluyen cuatro casos
nuevos de aislamiento y compatibilidad con referencias anteriores. También
aprobaron 27 pruebas de Personal, integraciones y sesión. Las pruebas de Empleados
con PostgreSQL real verificaron persistencia, recepción HTTP del Gimnasio,
versiones, duplicados, concurrencia, intención clínica y recuperación del
adaptador. Las 76 pruebas históricas y sus dos integraciones reales continúan
identificadas en la evidencia anterior.

### Construcción limpia y entorno

La construcción canónica de las ocho imágenes de aplicación finalizó con código
0 usando --pull y --no-cache. El frontend definitivo se construyó de nuevo con
esos mismos indicadores tras corregir el tipado de las pruebas nuevas. Docker Hub
respondió durante esta revisión. Los hashes de los registros locales se conservan
en la evidencia. Los registros completos están en output/clean-compose-build.log
y output/clean-compose-web-final.log, fuera del repositorio.

La instancia cc-own-rentals conserva sus recursos y bases existentes. Se actualizó
el contenedor web del mismo proyecto. No se crearon instancias adicionales ni se
eliminaron volúmenes o bases de datos. La URL de prueba es
http://localhost:64592/iniciar-sesion.

### Pendientes que mantienen abierta la auditoría

F22, F23 y F24 requieren CLINIC_BASE_URL, CLINIC_API_KEY y pacientes de prueba
autorizados para confirmar el recorrido con el Hospital. Las variables siguen
sin configurar en el archivo local y el contenedor. Los adaptadores y pantallas
están implementados y sus pruebas locales pasan. El error 503 visible y la
persistencia de la intención no acreditan una confirmación del proveedor.

La integración a main queda reservada a la revisión y aprobación del usuario.

## Alcance y método

Auditoría iniciada desde d5f25f1 sobre feature/auth-security-improvements.
Las correcciones de código se registraron en 0fe7c5a.
Se revisaron los handlers HTTP de Clientes, Flota, Alquileres y Empleados, el
enrutamiento del Gateway, los seis contratos OpenAPI y las rutas y acciones React.
El inventario anterior contenía 49 operaciones. Se incorporaron cuatro operaciones
para completar perfiles y estados, consulta de mantenimiento y gestión de roles.
El verificador documental comprueba las 53 operaciones contra el código.

El cliente web utiliza la sesión personal y el mismo API Gateway. Las cuentas
ADMIN y EMPLOYEE acceden a /operador. CUSTOMER utiliza catálogo y operaciones
propias. Los tres roles reservan con su propia identidad en /v1/me/reservations.
Las credenciales de aplicación conservan su uso técnico.

## Correcciones

- Clientes dispone de actualización de nombre y estado. Una versión
  persistida evita sobrescribir cambios concurrentes. La migración conserva los
  perfiles existentes sin sobrescribir datos históricos.
- Clientes y cuentas tienen navegación por páginas. Cada perfil permite abrir
  sus reservas desde el panel.
- Reservas operativas permite crear para un conductor, consultar disponibilidad,
  confirmar el importe, recuperar una respuesta perdida y abrir su ficha.
  El listado por cliente tiene paginación y enlaces a retiro, devolución y
  cancelación mediante los componentes existentes.
- Mantenimiento dispone de consulta de agenda y recuperación idempotente.
  La misma clave y cuerpo recupera el mismo período. Una clave reutilizada con
  otros datos y un período superpuesto se rechazan. Los consumidores anteriores
  pueden continuar enviando solicitudes sin el encabezado opcional.
- VehicleEditor permite editar los campos descriptivos existentes en el backend.
  La patente previamente asignada conserva su inmutabilidad. La baja es lógica.
  La ficha personal muestra los campos reales disponibles.
- Personal enlaza a la gestión de cuentas. Solo ADMIN asigna roles. La operación
  protege frente a cambios concurrentes y evita quitar el último administrador.
  Los permisos de una sesión cambian al emitir el siguiente JWT o al volver a
  ingresar. El registro laboral conserva su independencia de la cuenta de acceso.
- El selector de empleados del Hospital permite recorrer todas sus páginas.
  La consulta de reservas personales tiene acceso explícito en la navegación.

## Matriz de operaciones

Los identificadores B01 a B11 corresponden al recorrido de navegador de
scripts/ui-review/audit.mjs. roles.mjs verifica alquiler personal y restricciones
de los tres roles. La evidencia registrada se detalla al final del documento.
Una operación automática puede sostener una funcionalidad visible sin requerir
una pantalla independiente.

| Funcionalidad | Microservicio responsable | Endpoint | Pantalla del frontend | Roles autorizados | Estado inicial | Corrección realizada | Estado final | Evidencia de pruebas |
| --- | --- | --- | --- | --- | --- | --- | --- | --- |
| Vincular empleado activo y paciente verificado | Empleados / Hospital | POST /v1/employees/clinic/patient-links | Clinic / ClinicRequestView / ClinicBilling · /operador/hospital | ADMIN | Disponible | Conservado. selector de empleados permite avanzar por páginas | Persistencia local verificada | B09 y pruebas PostgreSQL de Empleados |
| Guardar intención durable y referencia local estable | Empleados / Hospital | POST /v1/employees/clinic/requests | Clinic / ClinicRequestView / ClinicBilling · /operador/hospital | ADMIN | Disponible | Recorrido conservado | Persistencia local verificada | B09 y pruebas PostgreSQL de Empleados |
| Leer intención local | Empleados / Hospital | GET /v1/employees/clinic/requests/{requestId} | Clinic / ClinicRequestView / ClinicBilling · /operador/hospital | ADMIN | Disponible | Recorrido conservado | Persistencia local verificada | B09 y pruebas PostgreSQL de Empleados |
| Enviar o recuperar explícitamente la misma intención idempotente | Empleados / Hospital | POST /v1/employees/clinic/requests/{requestId}/submit | Clinic / ClinicRequestView / ClinicBilling · /operador/hospital | ADMIN | Disponible | Recorrido conservado | Implementada. prueba con proveedor pendiente | Pruebas locales del adaptador y UI. Falta configuración externa |
| Consultar turno conocido o conciliar un ID verificado del hospital | Empleados / Hospital | POST /v1/employees/clinic/requests/{requestId}/refresh | Clinic / ClinicRequestView / ClinicBilling · /operador/hospital | ADMIN | Disponible | Recorrido conservado | Implementada. prueba con proveedor pendiente | Pruebas locales del adaptador y UI. Falta configuración externa |
| Informe de última intención por empleado | Empleados / Hospital | GET /v1/employees/reports/clinic | Clinic / ClinicRequestView / ClinicBilling · /operador/hospital | ADMIN / service técnico | Disponible | Recorrido conservado | Implementada. prueba con proveedor pendiente | Pruebas locales del adaptador y UI. Falta configuración externa |
| Médicos del hospital que aceptan turnos | Empleados / Hospital | GET /v1/employees/clinic/doctors | Clinic / ClinicRequestView / ClinicBilling · /operador/hospital | ADMIN | Disponible | Médicos desde el proveedor. error visible si falta conexión | Implementada. prueba con proveedor pendiente | Pruebas locales del adaptador y UI. Falta configuración externa |
| Facturación del hospital a Car Cruds por mes | Empleados / Hospital | GET /v1/employees/clinic/usage | Clinic / ClinicRequestView / ClinicBilling · /operador/hospital | ADMIN / service técnico | Disponible | Facturación real del proveedor. error visible si falta conexión | Implementada. prueba con proveedor pendiente | Pruebas locales del adaptador y UI. Falta configuración externa |
| Listar perfiles de clientes | Clientes | GET /v1/customers | Customers / CustomerCreate / CustomerEditor · /operador/clientes | ADMIN / EMPLOYEE / service técnico | Lista truncada en 200 perfiles | Páginas de 50 y navegación | Implementada | B03. PostgreSQL con versión y conflicto |
| Registrar un cliente conductor | Clientes | POST /v1/customers | Customers / CustomerCreate / CustomerEditor · /operador/clientes | ADMIN / EMPLOYEE | Disponible | Recorrido conservado | Implementada | B03. PostgreSQL con versión y conflicto |
| Consultar un perfil y su habilitación | Clientes | GET /v1/customers/{id} | Customers / CustomerCreate / CustomerEditor · /operador/clientes | ADMIN / EMPLOYEE / CUSTOMER / service técnico | Disponible | Recorrido conservado | Implementada | B03. PostgreSQL con versión y conflicto |
| Actualizar perfil y estado | Clientes | PUT /v1/customers/{id} | Customers / CustomerCreate / CustomerEditor · /operador/clientes | ADMIN / EMPLOYEE | Perfil sin operación de actualización | PUT con control optimista y editor web | Implementada | B03. PostgreSQL con versión y conflicto |
| Registrar una cuenta personal | Clientes | POST /v1/auth/register | AccountPortal · /registro, /iniciar-sesion, /perfil | Público | Disponible | Recorrido conservado | Implementada | B01 y roles.mjs. Sesión y cierre en navegador |
| Iniciar sesión personal | Clientes | POST /v1/auth/login | AccountPortal · /registro, /iniciar-sesion, /perfil | Público | Disponible | Recorrido conservado | Implementada | B01 y roles.mjs. Sesión y cierre en navegador |
| Cerrar sesión personal | Clientes | POST /v1/auth/logout | AccountPortal · /registro, /iniciar-sesion, /perfil | CUSTOMER / EMPLOYEE / ADMIN | Disponible | Recorrido conservado | Implementada | B01 y roles.mjs. Sesión y cierre en navegador |
| Consultar mi perfil | Clientes | GET /v1/auth/me | AccountPortal · /registro, /iniciar-sesion, /perfil | CUSTOMER / EMPLOYEE / ADMIN | Disponible | Recorrido conservado | Implementada | B01 y roles.mjs. Sesión y cierre en navegador |
| Rotar refresh token de un solo uso | Clientes | POST /v1/auth/refresh | Renovación automática de la sesión | Público | Disponible | Recorrido conservado | Implementada | account.session.test.tsx y api.session.test.ts |
| Listar cuentas de acceso | Clientes | GET /v1/admin/accounts | Accounts · Personal → Cuentas y roles | ADMIN | Requería administración SQL | API administrativa, paginación, control de rol previo y último ADMIN | Implementada | B07. pruebas reales de PostgreSQL |
| Asignar rol de acceso | Clientes | PUT /v1/admin/accounts/{id} | Accounts · Personal → Cuentas y roles | ADMIN | Requería administración SQL | API administrativa, paginación, control de rol previo y último ADMIN | Implementada | B07. pruebas reales de PostgreSQL |
| Lista compartida de empleados activos | Empleados | GET /v1/employees | Consulta compartida o diagnóstico de integración. estado laboral visible en Staff | ADMIN / Gimnasio / service técnico | Disponible | Recorrido conservado | Integración automática / técnica | Pruebas HTTP de Empleados. B08 para estado laboral |
| Alta administrativa explícita | Empleados | POST /v1/employees | Staff / StaffCreate / StaffEditor · /operador/personal | ADMIN | Disponible | Recorrido conservado | Implementada | B08 y B11. Staff.test.tsx |
| Lista administrativa con altas y bajas | Empleados | GET /v1/admin/employees | Staff / StaffCreate / StaffEditor · /operador/personal | ADMIN | Disponible | Recorrido conservado | Implementada | B08 y B11. Staff.test.tsx |
| Consultar registro administrativo | Empleados | GET /v1/employees/{id} | Staff / StaffCreate / StaffEditor · /operador/personal | ADMIN | Disponible | Recorrido conservado | Implementada | B08 y B11. Staff.test.tsx |
| Actualizar nombre y estado administrativo | Empleados | PUT /v1/employees/{id} | Staff / StaffCreate / StaffEditor · /operador/personal | ADMIN | Disponible | Recorrido conservado | Implementada | B08 y B11. Staff.test.tsx |
| Dar de baja lógica un empleado | Empleados | DELETE /v1/employees/{id} | Staff / StaffCreate / StaffEditor · /operador/personal | ADMIN | Disponible | Recorrido conservado | Implementada | B08 y B11. Staff.test.tsx |
| Estado laboral de un empleado conocido | Empleados | GET /v1/employees/{id}/status | Consulta compartida o diagnóstico de integración. estado laboral visible en Staff | ADMIN / Gimnasio / service técnico | Disponible | Recorrido conservado | Integración automática / técnica | Pruebas HTTP de Empleados. B08 para estado laboral |
| Informar integraciones todavía no configuradas | Empleados | GET /v1/employees/integrations | Consulta compartida o diagnóstico de integración. estado laboral visible en Staff | ADMIN / service técnico | Disponible | Recorrido conservado | Integración automática / técnica | Pruebas HTTP de Empleados. B08 para estado laboral |
| Recibir evidencia del gimnasio en Car Cruds | Empleados | POST /v1/employees/membership-evidence | Recepción automática del emisor Gimnasio | Gimnasio | Disponible | Recorrido conservado | Integración máquina a máquina. exenta de formulario | Pruebas HTTP y PostgreSQL de Empleados. productor externo pendiente |
| Informe interno de membresías, uso y gastos | Empleados | GET /v1/employees/reports/memberships | Memberships / MembershipHistory · /operador/gimnasio | ADMIN / service técnico | Disponible | Recorrido conservado | Implementada | B10, R06, Integrations.test.tsx y recepción con PostgreSQL real |
| Historial de evidencia de membresía de un empleado | Empleados | GET /v1/employees/{id}/membership-evidence | Memberships / MembershipHistory · /operador/gimnasio | ADMIN | Disponible | Recorrido conservado | Implementada | B10, R06, Integrations.test.tsx y recepción con PostgreSQL real |
| Listar el catálogo fuente | Flota | GET /v1/vehicles | Fleet / VehicleEditor y Catalog / VehicleDetail | ADMIN / EMPLOYEE / CUSTOMER / service técnico | Disponible | Recorrido conservado | Implementada | B02, B06, B11. MongoDB y pruebas de versión |
| Registrar un vehículo y su cambio de catálogo | Flota | POST /v1/vehicles | Fleet / VehicleEditor y Catalog / VehicleDetail | ADMIN / service técnico | Disponible | Recorrido conservado | Implementada | B02, B06, B11. MongoDB y pruebas de versión |
| Buscar vehículos en el índice Solr | Flota | GET /v1/vehicles/search | Fleet / VehicleEditor y Catalog / VehicleDetail | ADMIN / EMPLOYEE / CUSTOMER / service técnico | Disponible | Recorrido conservado | Implementada | B02, B06, B11. MongoDB y pruebas de versión |
| Consultar la ficha de un vehículo | Flota | GET /v1/vehicles/{id} | Fleet / VehicleEditor y Catalog / VehicleDetail | ADMIN / EMPLOYEE / CUSTOMER / service técnico | Disponible | Ficha muestra los campos descriptivos reales | Implementada | B02, B06, B11. MongoDB y pruebas de versión |
| Actualizar un vehículo con control de versión | Flota | PUT /v1/vehicles/{id} | Fleet / VehicleEditor y Catalog / VehicleDetail | ADMIN / service técnico | Edición limitada a campos básicos | Edición y persistencia de año, kilometraje, color, combustible y descripción | Implementada | B02, B06, B11. MongoDB y pruebas de versión |
| Consultar la tarifa autoritativa | Flota | GET /v1/vehicles/{id}/quote | Consulta interna de tarifa, consumida por Alquileres | ADMIN / service técnico | Disponible | Recorrido conservado | Automática, exenta de pantalla | Pruebas de Flota y B04 |
| Reencolar el catálogo para reconstruir la búsqueda | Flota | POST /v1/vehicles/reindex | Fleet · Actualizar índice | ADMIN / service técnico | Disponible | Recorrido conservado | Implementada | OperatorApp.test.tsx. indexación real observada en B06 |
| Consultar disponibilidad de una instancia | Plataforma / Gateway | GET /internal/ready | Infraestructura o sesión interna | ADMIN / service técnico | Disponible | Recorrido conservado | Técnica, exenta de pantalla | Suite Go de plataforma y gateway |
| Leer métricas Prometheus de una instancia | Plataforma / Gateway | GET /internal/metrics | Infraestructura o sesión interna | ADMIN / service técnico | Disponible | Recorrido conservado | Técnica, exenta de pantalla | Suite Go de plataforma y gateway |
| Consultar el acceso autenticado | Plataforma / Gateway | GET /v1/session | Infraestructura o sesión interna | ADMIN / CUSTOMER / Gimnasio / service técnico | Disponible | Recorrido conservado | Técnica, exenta de pantalla | Suite Go de plataforma y gateway |
| Consultar disponibilidad y precio | Alquileres | GET /v1/availability | VehicleDetail y ReservationCreate | CUSTOMER / EMPLOYEE / ADMIN / service técnico | Disponible | Recorrido conservado | Implementada | B04, B06 y roles.mjs |
| Listar las reservas del conductor | Alquileres | GET /v1/reservations | Reservations, ReservationList y ReservationCreate · /operador/reservas | ADMIN / EMPLOYEE / CUSTOMER / service técnico | Listado solo disponible por API | Listado paginado por conductor, enlazado desde Clientes | Implementada | B04, R01/R03, idempotencia, consulta, retiro y devolución reales |
| Confirmar una reserva idempotente | Alquileres | POST /v1/reservations | Reservations, ReservationList y ReservationCreate · /operador/reservas | ADMIN / EMPLOYEE / CUSTOMER / service técnico | Creación operativa sin formulario | Formulario con cliente, vehículo, disponibilidad, importe y recuperación | Implementada | B04, R01/R03, idempotencia, consulta, retiro y devolución reales |
| Consultar el estado actual de una reserva | Alquileres | GET /v1/reservations/{id} | Reservations, ReservationList y ReservationCreate · /operador/reservas | ADMIN / EMPLOYEE / CUSTOMER / service técnico | Disponible | Recorrido conservado | Implementada | B04, R01/R03, idempotencia, consulta, retiro y devolución reales |
| Cancelar una reserva pendiente de retiro | Alquileres | DELETE /v1/reservations/{id} | Reservations, ReservationList y ReservationCreate · /operador/reservas | ADMIN / EMPLOYEE / CUSTOMER / service técnico | Disponible | Recorrido conservado | Implementada | B04, R01/R03, idempotencia, consulta, retiro y devolución reales |
| Registrar el retiro del vehículo | Alquileres | POST /v1/reservations/{id}/pickup | Reservations, ReservationList y ReservationCreate · /operador/reservas | ADMIN / EMPLOYEE / service técnico | Disponible | Recorrido conservado | Implementada | B04, R01/R03, idempotencia, consulta, retiro y devolución reales |
| Registrar la devolución del vehículo | Alquileres | POST /v1/reservations/{id}/return | Reservations, ReservationList y ReservationCreate · /operador/reservas | ADMIN / EMPLOYEE / service técnico | Disponible | Recorrido conservado | Implementada | B04, R01/R03, idempotencia, consulta, retiro y devolución reales |
| Bloquear un período por mantenimiento | Alquileres | POST /v1/maintenance | Maintenance · /operador/mantenimiento | ADMIN / EMPLOYEE / service técnico | Sin consulta y sin recuperación después de respuesta perdida | Agenda paginada y reenvío idempotente con clave estable | Implementada | B05, R02/R05 y concurrencia real PostgreSQL |
| Consultar agenda de mantenimiento | Alquileres | GET /v1/maintenance | Maintenance · /operador/mantenimiento | ADMIN / EMPLOYEE / service técnico | Sin consulta y sin recuperación después de respuesta perdida | Agenda paginada y reenvío idempotente con clave estable | Implementada | B05, R02/R05 y concurrencia real PostgreSQL |
| Operación de alquiler propio | Alquileres | GET /v1/me/reservations | MyRentals, Checkout, Lookup y ReservationDetail · /cuenta | CUSTOMER / EMPLOYEE / ADMIN | Disponible | Recorrido conservado | Implementada | roles.mjs para ADMIN, EMPLOYEE y CUSTOMER. live.test.tsx |
| Operación de alquiler propio | Alquileres | POST /v1/me/reservations | MyRentals, Checkout, Lookup y ReservationDetail · /cuenta | CUSTOMER / EMPLOYEE / ADMIN | Disponible | Recorrido conservado | Implementada | roles.mjs para ADMIN, EMPLOYEE y CUSTOMER. live.test.tsx |
| Operación de alquiler propio | Alquileres | GET /v1/me/reservations/{id} | MyRentals, Checkout, Lookup y ReservationDetail · /cuenta | CUSTOMER / EMPLOYEE / ADMIN | Disponible | Acceso directo a consulta desde navegación de Cuenta | Implementada | roles.mjs para ADMIN, EMPLOYEE y CUSTOMER. live.test.tsx |
| Operación de alquiler propio | Alquileres | DELETE /v1/me/reservations/{id} | MyRentals, Checkout, Lookup y ReservationDetail · /cuenta | CUSTOMER / EMPLOYEE / ADMIN | Disponible | Recorrido conservado | Implementada | roles.mjs para ADMIN, EMPLOYEE y CUSTOMER. live.test.tsx |

## Pantallas, navegación y datos

Se revisaron AccountPortal y PersonalCatalog, Catalog, VehicleDetail, Checkout,
Lookup, ReservationDetail y MyRentals. En el panel se revisaron OperatorShell,
Dashboard, Fleet, VehicleEditor, Customers, CustomerCreate, Reservations,
Maintenance, Staff, StaffCreate, StaffEditor, Clinic, ClinicRequestView,
ClinicBilling, Memberships y MembershipHistory.

Los formularios usan el gateway y muestran errores de validación, permiso,
conflicto, dependencia o resultado incierto. Las ilustraciones CarArt están
rotuladas como referenciales. Los perfiles, importes, disponibilidad, reservas,
mantenimiento y reportes provienen del backend. Los indicadores del Hospital
indican cuando resumen una página parcial del informe.

La reserva operativa y el mantenimiento conservan una referencia en sessionStorage.
Un resultado incierto mantiene la referencia para recuperarlo. Las pruebas de
navegador interrumpen la respuesta después del commit y comprueban que el reenvío
devuelve el mismo identificador. Las cancelaciones, entrega, devolución y baja de
personal mantienen su confirmación explícita.

## Infraestructura y operaciones exentas

Se conservaron microservicios, balanceador, Redis, Solr, RabbitMQ, PostgreSQL,
MongoDB, Jaeger y las configuraciones de Prometheus y Grafana. Los endpoints
/internal/ready y /internal/metrics, la consulta de sesión del gateway, la tarifa
interna autoritativa y las comunicaciones automáticas de integración tienen
consumidores técnicos. El indexador y los consumidores de eventos continúan
funcionando sin acciones gráficas por cada mensaje.

POST /v1/employees/membership-evidence recibe la identidad del emisor Gimnasio.
El usuario ADMIN consulta el resultado y su historial desde Gimnasio. Un formulario
que permitiese a ADMIN o EMPLOYEE fingir evidencia del emisor ampliaría sus
permisos y se excluye del flujo humano.

## Evidencia y límites

El informe de [evidencia registrada](evidence/auditoria-frontend-backend-2026-12-06.json)
contiene identificadores de datos ficticios y resultados observados del recorrido
de navegador. Se aprobaron B01 a B11, las comprobaciones de roles.mjs y 76 pruebas
del frontend, incluidas las dos integraciones optativas con servicios reales.

La suite Go y go vet aprobaron. Las pruebas con PostgreSQL real verificaron
actualización de estado y versión, conflictos, protección del último ADMIN,
reintentos concurrentes de mantenimiento y rechazo de superposiciones. La prueba
de Flota verificó actualización explícita de metadatos en registros históricos y
conservación del comportamiento de consumidores anteriores.

El validador OpenAPI comprobó 53 operaciones, 288 ejemplos, cobertura de handlers
y recursos Swagger. Las pantallas nuevas de reservas, mantenimiento y cuentas se
inspeccionaron en 1440 y 390 píxeles, con desborde horizontal cero.

| Evidencia | Recorrido comprobado |
| --- | --- |
| B01 | Registro, sesión, perfil, cierre e ingreso por correo y contraseña |
| B02 | Alta, edición y recarga del vehículo con todos sus campos |
| B03 | Registro del conductor y actualización persistida del perfil |
| B04 | Reserva operativa, pérdida de respuesta, recuperación con el mismo ID, listado, retiro y devolución |
| B05 | Mantenimiento con respuesta perdida, recuperación con el mismo ID y consulta de agenda |
| B06 | Búsqueda indexada, filtros, ordenamiento y navegación del catálogo |
| B07 | Asignación de EMPLOYEE a una cuenta ficticia, nuevo ingreso y restitución de CUSTOMER |
| B08 | Alta, consulta, edición y recarga de empleado |
| B09 | Vinculación e intención locales. recarga de la solicitud y error 503 visible al enviar sin proveedor |
| B10 | Informe e historial del gimnasio por período, incluidos datos faltantes |
| B11 | Bajas lógicas de empleado y vehículo con respuesta persistida |

Las reservas personales de los tres roles, cancelación, aislamiento por identidad,
permisos operativos y cierre de sesión se verificaron además con roles.mjs.
Los vehículos y empleados creados en intentos de prueba anteriores recibieron
bajas lógicas, conservando reservas, solicitudes e historia.

La instancia local carece de CLINIC_BASE_URL y CLINIC_API_KEY. Se buscaron
configuraciones locales y respaldos del proyecto. El usuario autorizó turnos de
prueba si existía una configuración disponible y se solicitó completar esa
configuración. La vinculación, intención y consulta locales se prueban con identificadores ficticios y PostgreSQL real. Esos identificadores locales no acreditan pacientes existentes en el proveedor. El envío, confirmación, conciliación, médicos y facturación
contra el Hospital requieren el proveedor autorizado.

El entorno local no se presenta como evidencia de una nueva prueba conjunta con
Hospital o Gimnasio. La ausencia de evidencia del gimnasio se muestra como dato
faltante. Se preservan los contratos, adaptadores, controles de identidad e
historiales existentes.

## Prueba local

Abrir http://localhost:64592/iniciar-sesion con las cuentas locales ya entregadas.
ADMIN y EMPLOYEE ingresan a /operador. CUSTOMER ingresa a /panel.
Las contraseñas permanecen fuera del repositorio.

Los scripts de navegador leen BROWSER, TEST_ADMIN_PASSWORD,
TEST_EMPLOYEE_PASSWORD y TEST_CUSTOMER_PASSWORD desde el entorno del proceso.
ROLES_TEST_URL permite seleccionar un origen de loopback. audit.mjs genera el
informe local en output/audit-browser.json. Las pruebas crean datos ficticios
identificables, conservan la historia y utilizan bajas lógicas para sus vehículos
y empleados. No eliminan volúmenes ni bases existentes.


## Archivos modificados en la revisión final

| Archivo | Motivo |
| --- | --- |
| frontend/src/AccountPortal.tsx | Transmite identidad autenticada y reinicia el panel al cambiar de cuenta |
| frontend/src/App.tsx | Conserva la identidad en el contexto del editor de flota |
| frontend/src/operator/OperatorApp.tsx | Propaga accountID al contexto operativo |
| frontend/src/operator/shared.tsx | Declara la identidad de la cuenta en OperatorContext |
| frontend/src/operator/Booking.tsx | Separa reservas pendientes por cuenta y conserva referencias anteriores para revisión |
| frontend/src/operator/Rentals.tsx | Separa mantenimiento pendiente por cuenta y conserva referencias anteriores para revisión |
| frontend/src/operator/OperatorApp.test.tsx | Agrega cuatro regresiones de aislamiento y compatibilidad |
| frontend/src/operator/Staff.test.tsx | Completa la identidad de las sesiones de prueba |
| frontend/src/operator/Integrations.test.tsx | Completa la identidad de las sesiones de prueba |
| scripts/ui-review/recovery.mjs | Verifica recuperación entre usuarios, permisos y recepción/visualización de evidencia del gimnasio |
| docs/evidence/auditoria-cierre-2026-12-06.json | Registra pruebas nuevas, construcción limpia, métricas y pendientes |
| docs/AUDITORIA-FRONTEND-BACKEND.md | Actualiza el estado, la matriz, el inventario y las limitaciones |

La corrección se registró en daf9604 sobre feature/auth-security-improvements.
La actualización documental y la evidencia se publican en el siguiente commit de esa rama.
El cierre permanece pendiente de las pruebas del Hospital indicadas en F22 a F24.
