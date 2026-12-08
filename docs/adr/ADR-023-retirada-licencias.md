# ADR-023 — Retirada de la gestión de licencias de conducir

Fecha: 6 de diciembre de 2026. Estado: cambio de alcance autorizado explícitamente por el responsable del proyecto en la rama feature/auth-security-improvements. No acredita aprobación adicional de la cátedra. Reemplaza las menciones de licencias en ADR-001, ADR-003, ADR-014 y ADR-015. Complementa D1, D3 y D5.

## Contexto

RN-02 y RF-03 exigían gestionar la fecha de vencimiento de la licencia. El responsable confirmó retirar esa funcionalidad para simplificar el alcance. El enunciado académico no exige esta validación específica.

## Decisión

Clientes conserva identificador, nombre, estado activo/inactivo y versión optimista. Se retiran los atributos de licencia y el marcador registeredAccount, que solo justificaba la excepción de elegibilidad de cuentas personales. Las cuentas y perfiles se siguen creando en la misma transacción.

Alquileres consulta Clientes mediante su adaptador HTTP y exige estado activo tanto al reservar como al retirar. El contrato mínimo entre servicios contiene id y active. Se mantienen la validación de identidad de la respuesta, presupuesto temporal y límites del cuerpo. La devolución sigue dependiendo del estado ACTIVE y permite cerrar un alquiler incluso si el cliente fue desactivado después del retiro.

No existía un endpoint exclusivo de licencias: se retira ese campo de POST, PUT y GET de Clientes. El contrato de Clientes pasa a 0.4.0 y el de Alquileres a 0.3.0; las herramientas y consumidores incluidos se actualizan conjuntamente. La API v1 conserva sus rutas y controles de permisos.

El frontend elimina columnas, campos, mensajes y validaciones de licencias. El editor conserva nombre, estado y control de concurrencia. Se mantiene el panel y la navegación existente.

## Persistencia y compatibilidad

La migración 006 marca license_valid_until como dato histórico y permite NULL. Las migraciones anteriores se conservan. No se elimina la columna ni se borran valores. Las consultas y escrituras activas ya no leen ni actualizan ese campo. Los perfiles nuevos lo dejan en NULL. El cambio no requiere transformación de los otros datos.

Los clientes HTTP antiguos deben retirar los campos eliminados de sus solicitudes, ya que el servidor valida los campos desconocidos. Los valores históricos no se exponen mediante la API actual.

## Alternativas

Se descartó ocultar únicamente los campos porque mantendría reglas inaccesibles en el backend. Se descartó eliminar físicamente la columna para evitar pérdida de información histórica.

## Consecuencias y validación

El flujo es registro e inicio de sesión, reserva disponible, retiro operativo, devolución y finalización. Se conservan fechas, estados, permisos, mantenimiento, exclusión de agenda, precio e idempotencia. Hospital y Gimnasio conservan sus contratos e implementación.

La evidencia y los resultados reproducibles se registran en [la revisión del cambio](../RETIRADA-LICENCIAS.md). Los documentos JSON de auditorías anteriores son evidencia histórica y sus menciones a licencias no describen el comportamiento vigente.
