# ADR-017 — Capacidad compartida de Empleados

> **Estado vigente — 09/12/2026:** el contrato implementado es [employees-openapi.json](../contracts/employees-openapi.json) **0.5.0** (OpenAPI 3.0.3), publicado en Azure. Las notas siguientes conservan las versiones de su fecha (0.3.0, 0.4.0). La aceptación desde el backend del gimnasio sigue pendiente. La práctica de versionado observada y una política propuesta, todavía no acordada, se registran en la sección [Versionado del contrato](#versionado-del-contrato--9-de-diciembre-de-2026).

> **Historial para el operador — 11/11/2026:** el contrato pasa a 0.5.0 al agregar `GET /v1/employees/{id}/membership-evidence` (solo `admin`), que lee las versiones recibidas. Es un cambio aditivo: el gimnasio sigue usando las mismas tres operaciones de la 0.4.0.

> **Entrega al gimnasio — 10/11/2026:** el contrato vigente en código es 0.4.0 (especificación OpenAPI 3.0.3). Caddy sirve el archivo versionado y `checkshared` permite compararlo desde la red consumidora. Se mantiene el Bearer opaco por aplicación con un vencimiento RFC3339 configurable para `gym`. El gimnasio informó que implementó su lado del intercambio. Falta verificar el entorno HTTPS y ejecutar la prueba bilateral. [Guía de integración](../contracts/INTEGRACION_GIMNASIO.md)

> **Complemento clínico — 23/10/2026:** [ADR-019](ADR-019-consumo-turnos-socios.md) adapta el consumo clínico y lleva su contrato administrativo a 0.3.0. Las notas de migración pendiente conservan su corte histórico.

> **Revisión de alcance — 23/10/2026:** [ADR-018](ADR-018-empleados-sin-candidatos.md) retira candidatos y limita nuevas vinculaciones, intenciones y primer envío de turnos a empleados activos; conserva historia y seguimiento previo de inactivos. Los cuerpos y resultados siguientes mantienen sus fechas históricas. Los contratos propios actuales son personal/gimnasio 0.3.0 y clínica 0.2.0; la lista y membresías del gimnasio no cambian. La migración al contrato Turnos para socios publicado posteriormente por el hospital queda pendiente.

> **Complemento — consulta de estado laboral:** la sección siguiente lleva el contrato de personal/gimnasio a 0.4.0 al agregar `/status`; lista y membresías conservan el formato de 0.3.0.

## Revisión del 23 de octubre: vinculación y bajas

El gimnasio comunicó el flujo confirmado por el profesor: consulta de empleados, vinculación manual con socio y envío de evidencia. Se conserva la proyección mínima de lista; no se agrega DNI/email ni un alta automática. El ID no cambia por edición, baja lógica o reactivación y no se reasigna por la API.

Para evitar inferir bajas de un recorrido paginado se agrega GET `/v1/employees/{id}/status`, limitado a identidad y estado laboral, con acceso gym/admin/service. No concede acceso administrativo ni cancela una membresía, y es compatible con [ADR-018](ADR-018-empleados-sin-candidatos.md): solo concierne a empleados registrados, activos o inactivos. OpenAPI 0.4.0 es una extensión compatible de la lista y la evidencia de 0.3.0. Se eligió esta consulta acotada antes que exponer toda la administración o exigir eventos externos aún no acordados.

[ACUERDO-GIMNASIO](../ACUERDO-GIMNASIO.md) registra el perfil mensual propuesto y la elección del responsable de Car Cruds: costo neto repartido por meses contratados, con meses parciales pendientes. Car Cruds no calcula tarifas ni convierte desconocidos en cero; conserva fechas, historia y correcciones. Las definiciones semánticas y el acceso requieren confirmación del gimnasio, sin atribuir aprobación inexistente.

## Actualización del 22 de octubre de 2026

Se conserva el sentido original: gimnasio consume la lista de Car Cruds y proporciona membresías, uso y gastos. Se retiró el alta saliente al gimnasio agregada posteriormente, por solicitud del responsable del proyecto. No se modifica el repositorio del otro equipo ni se implementa el hospital en esta etapa.

Se ofrece una devolución HTTP entrante propia y un informe privado, documentados en [COMUNICACION-GIMNASIO](../COMUNICACION-GIMNASIO.md) y OpenAPI propio 0.2.0. Es una implementación local propuesta, no un contrato aceptado por Pablo. `MembershipInbox` sustituye el puerto de consulta de membresías sin adaptador: persiste instantáneas e historia en PostgreSQL, con transacción y bloqueo por empleado/período. Se autentica el origen, valida la existencia del empleado y conserva hechos desconocidos. Una versión mayor reemplaza, una repetición no suma y un atraso no retrocede; un conflicto devuelve 409. La historia y la evidencia vigente se confirman juntas. Los totales distinguen moneda, costo y gasto, con faltantes y control de desbordamiento.

No se agregan tarifas, facturación, asistencia inferida ni operaciones del proveedor. Persisten los acuerdos pendientes sobre semántica económica, identidad, períodos, aceptación de la devolución, despliegue y prueba conjunta. Las secciones siguientes conservan el contexto histórico de la decisión.

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D8: contrato propio |
| Versión documental | 0.4 |
| Fecha | 9 de diciembre de 2026 (estado vigente y versionado); decisión original del 14 de octubre de 2026 |
| Estado | Contrato 0.5.0 implementado y publicado en Azure; aceptación desde el backend del gimnasio pendiente; política de versionado no acordada |
| Reemplaza | [ADR-008](ADR-008-contrato-propio.md) para la integración entre grupos |

## 1. Contexto

El grupo comunicó que el gimnasio consumirá una lista de empleados y devolverá uso/no uso de membresías para controlar gastos. La capacidad anterior de disponibilidad/reservas no satisface ese intercambio. Car Cruds también consumirá turnos de una clínica dentro del flujo de personal.

## 2. Decisión propuesta

Empleados publica la lista propia a través del gateway. La propuesta inicial se conserva en [employees-openapi-draft.json](../contracts/employees-openapi-draft.json) y [su documentación](../contracts/EMPLOYEES.md); el contrato implementado se identifica en la sección de avance. Ruta, campos mínimos, población y paginación son propuestas internas para revisión; no se presentan como acuerdos alcanzados.

La identidad de aplicación del gimnasio tendrá permiso de lectura limitado, con autorización sobre los registros y datos compartidos. No se exponen candidatos, datos de clientes, credenciales o datos médicos. La población de empleados, las bajas y el identificador externo se acordarán expresamente.

La devolución del uso requiere un contrato independiente del listado: mecanismo, identidad, período, significado y reglas de repetición/corrección están pendientes. Empleados utiliza la evidencia para un informe administrativo y conserva incertidumbre cuando falta información. La lectura tiene una consecuencia de negocio en el control de beneficios, que deberá validarse y demostrarse con el grupo consumidor.

El contrato de reservas 1.0.0 y su mock se conservan como referencia histórica. La versión de la nueva API no renombra ni modifica ese contrato. La evolución compatible y las transiciones de versiones se acordarán antes de que exista un consumidor operativo; no se declara compatibilidad con un acuerdo todavía inexistente.

## 3. Alternativas

| Alternativa | Evaluación |
| --- | --- |
| Mantener reservas como capacidad para el gimnasio | No corresponde al intercambio comunicado |
| Acceso directo a la base de Empleados | Acopla esquemas y elude permisos y contrato |
| Publicar todos los datos del personal | Agrega datos innecesarios para el beneficio y dificulta controlar accesos |
| Acordar la lista y la devolución antes de formalizar el borrador | Reduce revisiones, pero retrasa la discusión; se elige un borrador claramente identificado para facilitarla |

## 4. Consecuencias y límites

El gimnasio puede integrar una capacidad administrativa sin acceder a bases internas. La empresa asume mantener el contrato y la disponibilidad publicados. Existe servidor local de Empleados y configuración de credenciales fuera de Git; URL pública y prueba conjunta con el consumidor permanecen pendientes.

La lista por sí sola no determina cuánto debe pagar la empresa: las tarifas y reglas de imputación están pendientes. La separación y los permisos propios están implementados; el significado externo del uso debe acordarse antes de integrar.

## 5. Validación prevista

Revisar el borrador con el consumidor, validar formato y referencias, aportar ejemplos acordados, probar autenticación/población/paginación y compatibilidad y demostrar el informe con devolución real. Las verificaciones propias ejecutadas y los acuerdos externos pendientes se registran en la sección de avance.

Acuerdos pendientes y fuentes de referencia: [INTEGRACIONES.md](../INTEGRACIONES.md). Material de cátedra: teoría 02, 06 y 08; práctica 01 y 02 dentro de `clases.zip`.


## Revisión de alcance — 11 de octubre de 2026

Se amplía la propuesta sin cambiar las fronteras ni las tecnologías: Gimnasio corresponde al grupo de Pablo y Clínica al hospital de Octi. El gimnasio consume empleados y administra membresías/costos; Empleados incorporará los datos económicos individuales y totales por período, con deduplicación, correcciones y separación por moneda. Uso y gasto se tratan como evidencias distintas.

El flujo del hospital comprende empleados registrados, además del flujo previo de candidatos: información de quién necesita consulta, solicitud de turno desde Empleados y seguimiento de modificaciones/cancelaciones/reprogramaciones administradas por el proveedor. Persistirá la relación entre empleado, necesidad, intención local, turno externo y evidencia de estado, sin interpretar un timeout como ausencia ni repetir comandos sin recuperación acordada.

El alcance de membresías/costos y turnos continúa sin implementar ni acordar con los equipos externos. No se modifica el borrador de lista para inventar contratos económicos o médicos. Consultar INTEGRACIONES, RF-19/HU-23 y RN-21/RN-22 para los acuerdos y verificaciones pendientes. La revisión anterior del registro se conserva en Git.

## Avance de implementación — 14 de octubre de 2026

[employees-openapi.json](../contracts/employees-openapi.json), OpenAPI 3.0.3 versión 0.1.0, describe la API propia implementada. GET /v1/employees devuelve únicamente employeeId/displayName de activos; admite gym/admin/service, page desde 1 y pageSize 20 con máximo 100. Conteo e ítems comparten una instantánea READ ONLY REPEATABLE READ por página, con orden estable; no hay instantánea entre páginas. Candidatos y operaciones administrativas quedan restringidos a admin. Pruebas reales y recorrido por gateway verifican formato, permisos y separación. El borrador anterior se conserva histórico. Aceptación del consumidor, población/bajas, identidad externa, URL pública y devolución de membresías/gastos continúan pendientes.

## Complemento: consulta de estado laboral

Para evitar inferir bajas de un recorrido paginado se agrega `GET /v1/employees/{id}/status`, limitado a identidad y estado laboral, con acceso `gym`, `admin` y `service`. No concede acceso administrativo ni cancela membresías, y es compatible con ADR-018: solo concierne a empleados registrados, activos o inactivos. El contrato propio pasa a 0.4.0 como extensión compatible de lista y evidencia. Se prefirió esta consulta acotada a exponer la administración completa o a exigir eventos externos no acordados. Es una propuesta de Car Cruds: [ACUERDO-GIMNASIO](../ACUERDO-GIMNASIO.md) registra lo que falta confirmar con el gimnasio.

## Versionado del contrato — 9 de diciembre de 2026

### Práctica observada

La siguiente secuencia se reconstruye desde este registro, [ADR-018](ADR-018-empleados-sin-candidatos.md) y el historial de Git de `docs/contracts/employees-openapi.json`. Describe lo que se hizo; no constituye una política acordada.

| Versión | Cambio | Tipo |
| --- | --- | --- |
| 0.1.0 | Lista mínima de empleados activos y administración propia, que incluía candidatos (14/10) | Inicial |
| 0.2.0 | Recepción de evidencia de membresías e informe (22/10) | Aditivo |
| 0.3.0 | Retirada de candidatos ([ADR-018](ADR-018-empleados-sin-candidatos.md)) | Incompatible para consumidores administrativos; sin efecto para el gimnasio |
| 0.4.0 | `GET /v1/employees/{id}/status` | Aditivo |
| 0.5.0 | `GET /v1/employees/{id}/membership-evidence`, solo `admin` (commit `bcc4aac`, 10/11) | Aditivo |

- La versión se declara en `info.version` del OpenAPI y en la documentación. La CI valida contratos y ejemplos ([workflow del backend](../../.github/workflows/ci.yml)).
- Todos los cambios, aditivos o incompatibles, incrementaron la versión menor dentro de `0.x`. No hubo período de convivencia ni aviso de obsolescencia.
- El 22/10 el número 0.2.0 se usó para el alta saliente al gimnasio ([registro retirado](ADR-018-alta-gimnasio.md)). Se revirtió el mismo día y luego se reutilizó para la evidencia de membresías.
- Las operaciones que usa el gimnasio (lista, estado y envío de evidencia) no cambiaron de forma desde que se publicaron.

### Política propuesta, pendiente de acuerdo con el equipo y el gimnasio

Se propone, **sin que esté acordada ni aplicada**:

1. Publicar 1.0.0 cuando el gimnasio acepte el contrato desde su backend.
2. Desde 1.0.0, los cambios aditivos incrementan la versión menor y los incompatibles la mayor, con una ruta o versión anterior disponible durante un período acordado.
3. No reutilizar un número ya publicado.
4. Registrar cada versión con fecha en este ADR.

Hasta su acuerdo, rige la práctica observada.
