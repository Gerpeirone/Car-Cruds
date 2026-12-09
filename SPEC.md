# Especificación de alcance y requisitos

> **Estado actualizado — 09/12/2026:** dos afirmaciones anteriores quedaron superadas y se conservan con su fecha.
>
> - **Publicación (nota del 08/11):** la interfaz está publicada en Azure desde el 11/11/2026 (<https://57-156-56-201.sslip.io>) y la revisión en navegador se completó el 9/11 ([ADR-020](docs/adr/ADR-020-frontend-alquiler.md)).
> - **RN-15 a RN-19 (sección 5):** ya no dependen de contratos inexistentes. Del lado de Car Cruds están implementados la recepción versionada de evidencia de membresías y su informe ([ADR-017](docs/adr/ADR-017-contrato-empleados.md)), y la solicitud, seguimiento e informe de turnos con resultado desconocido explícito ([ADR-019](docs/adr/ADR-019-consumo-turnos-socios.md), [ADR-024](docs/adr/ADR-024-consumo-turnos-ampliado.md)). El 10/11 se registró un turno real.
>
> Siguen pendientes la aceptación desde el backend del gimnasio, la semántica de meses parciales, el ensayo conjunto de caída de los proveedores (RN-20) y la indicación médica del hospital (RN-21).

> **Planificación de entrega 3 — 08/11/2026:** [etapas](docs/ENTREGA-3.md) y [especificación F3-01](docs/FRONTEND-ALQUILER.md) documentan el primer frontend del alquiler. FE-A01 a FE-A10 detallan acceso de laboratorio, búsqueda, disponibilidad, reserva idempotente y consulta/cancelación por código sobre la API vigente. F3-01 está implementado en la entrega 3 (PR #8); [evidencia y límites de verificación](docs/EVIDENCIA-FRONTEND.md). La publicación cloud y la revisión visual en navegador siguen pendientes.

**Alcance vigente — 08/11/2026:** Empleados administra exclusivamente personal registrado, membresías y seguimiento administrativo de turnos. Nuevos vínculos, intenciones y envíos que puedan crear requieren empleado activo; la baja permite consultar y actualizar evidencia previa, sin cancelación automática. El hospital publica Turnos para socios 1.0.0 y su adaptador autenticado e idempotente está integrado en `main`.

La [revisión actual](docs/REVISION-E2-2026-11-08.md) verifica dependencias reales, recepción propia de membresías y contrato hospitalario aislado. El gimnasio de Pablo consume la lista de empleados; Car Cruds consume los turnos del hospital de Octi. Acceso operativo, devolución aceptada por el gimnasio y ensayo conjunto siguen pendientes. La indicación médica proveniente del hospital requiere una capacidad externa todavía no publicada. Los [pendientes actuales](docs/PENDIENTES-E2.md) precisan los aportes necesarios.

| Campo | Valor |
| --- | --- |
| Proyecto | Car Cruds |
| Versión documental | 0.6 |
| Fecha de revisión | 9 de diciembre de 2026 |
| Estado | Especificación vigente con cobertura parcial verificada del backend |
| Hito | Entrega 2: 23 de octubre de 2026 |

Este documento establece el alcance funcional y las reglas del sistema de alquiler de vehículos. La revisión incorpora el feedback docente comunicado por el grupo: Load Balancer, microservicio de Empleados y definición de épicas, historias, requerimientos y patrones antes de programar. El backend propio se implementó y se verificó localmente; esta especificación mantiene el alcance completo y distingue los acuerdos externos pendientes. La evidencia y sus límites se registran en [ESTADO-IMPLEMENTACION](docs/ESTADO-IMPLEMENTACION.md).

> **Cambio de alcance — 06/12/2026:** por decisión explícita del responsable del proyecto se retira la gestión y validación de licencias de conducir de RN-02 y RF-03. La habilitación depende del estado activo del cliente. Esta revisión no afirma una nueva aprobación docente. Véase [ADR-023](docs/adr/ADR-023-retirada-licencias.md).

## 1. Problema y objetivo

Una concesionaria administra una flota para alquiler. Necesita asignar autos a clientes, preservar el precio acordado y controlar reserva, retiro y devolución. Dos clientes no pueden reservar el mismo auto durante períodos superpuestos. Un auto aún no devuelto tampoco puede entregarse a otro cliente.

La empresa también necesita gestionar su personal: intercambiar con el gimnasio el listado de empleados y la información de uso de membresías, y solicitar consultas médicas para empleados registrados y activos mediante los turnos de una clínica. Los informes administrativos deben mostrar qué datos están confirmados y cuáles faltan. Esta ampliación no cambia las reglas de reserva ni la autoridad de Alquileres.

## 2. Actores

| Actor | Objetivo |
| --- | --- |
| Cliente | Buscar, cotizar, reservar, consultar y cancelar su reserva |
| Operador | Administrar catálogo/clientes, registrar retiro y devolución, bloquear períodos por mantenimiento |
| Responsable de personal | Gestionar empleados; solicitar revisiones y consultar informes de turnos y membresías |
| Gimnasio, sistema consumidor | Consumir la lista de empleados y comunicar el uso o no uso de membresías |
| Clínica, sistema proveedor | Ofrecer la capacidad de turnos para consultas médicas de empleados registrados y activos |

La identidad del gimnasio identifica una aplicación con un permiso acotado. Un empleado no es un cliente conductor. Su alta laboral exige una decisión administrativa autorizada. Los identificadores de vinculación externa, permisos, población compartida y protocolos se acordarán según [el registro de integraciones](docs/INTEGRACIONES.md).

## 3. Alcance funcional

- Catálogo de vehículos con características y tarifa diaria vigente.
- Búsqueda indexada, paginación, filtros por marca/categoría/transmisión/plazas y orden por tarifa.
- Registro de clientes y habilitación del conductor según reglas del proyecto.
- Consulta de disponibilidad y cálculo del precio para fechas seleccionadas.
- Reserva, cancelación previa al retiro, retiro y devolución.
- Bloqueos de agenda por mantenimiento; historial de reservas y alquileres.
- Gestión administrativa de empleados en un cuarto microservicio de negocio.
- Lista de empleados publicada al gimnasio de Pablo; recepción o consulta de empleados con membresía, uso informado, costo individual y gastos por empleado, con informe de costos totales por período.
- Consumo del servicio de turnos de la clínica e informe de personas con turno confirmado, sin turno confirmado y con información pendiente de verificar.
- Capacidad compartida centrada en Empleados; el contrato y el mock de reservas de la entrega 1 se conservan como evidencia histórica.
- Frontend web, gateway, persistencia por servicio, comunicación HTTP y mensajería.
- Load Balancer explícito para distribuir solicitudes entre dos réplicas de Flota, conforme al diseño de D12.
- Consistencia de reservas, resiliencia, caché medida, observabilidad, pruebas y ejecución automatizada.

El diseño contempla el registro manual del cobro como parte del alquiler. Quedan fuera del alcance inicial la pasarela de pagos reales, la facturación fiscal, la venta de vehículos, la operación de múltiples sucursales, los seguros externos y el cálculo de multas, daños y combustible. Las ampliaciones se incorporarán mediante una revisión del alcance y de las decisiones afectadas.

La gestión de personal no incluye nómina, diagnóstico médico, determinación de aptitud, contratación automática, facturación del gimnasio ni cancelación automática de membresías. Los costos individuales y totales forman parte del alcance requerido. Su implementación depende de datos, moneda, período y reglas de imputación acordados con el gimnasio; el informe de uso no sustituye al informe de gastos. No se inventan tarifas ni se genera facturación del gimnasio.

## 4. Convenciones del dominio

1. Una sucursal opera en `America/Buenos_Aires` y los alquileres se planifican por días calendario completos.
2. El período es `[startsOn, endsOn)`: incluye el día inicial y excluye el final. Del 15 al 18 son tres días. Dos períodos que terminan y comienzan el mismo día no se superponen en la agenda.
3. La duración válida es de 1 a 30 días. El servicio real rechaza un inicio anterior a la fecha actual de la sucursal. El mock omite la restricción de fecha actual para que los ejemplos sean reproducibles.
4. Moneda inicial: ARS. Los importes se expresan en centavos enteros (`*Minor`); no se utiliza coma flotante para dinero.
5. Precio base = días × tarifa diaria. La tarifa y el total se congelan al reservar. Un cambio de tarifa posterior no modifica una reserva ya creada.
6. Consultar disponibilidad no garantiza una reserva. Al confirmar se vuelve a comprobar el período y el importe esperado.

Estas convenciones se aplican en Alquileres y sus pruebas; la aprobación académica y cualquier ampliación del alcance se registran por separado.

## 5. Reglas de negocio y criterios de aceptación

| Identificador | Regla | Criterio de aceptación |
| --- | --- | --- |
| RN-01 | Período válido | Inicio anterior al fin, fechas válidas y duración entre 1 y 30 días; datos inválidos se rechazan sin reservar |
| RN-02 | Cliente habilitado | La reserva requiere un cliente existente y activo; si está inactivo, se rechaza. El retiro revalida su estado activo |
| RN-03 | Exclusión de períodos | Para un auto, dos reservas que ocupan agenda no pueden satisfacer `inicioA < finB` y `inicioB < finA` simultáneamente |
| RN-04 | Concurrencia | Frente a dos solicitudes válidas que compiten simultáneamente por un período libre del mismo auto, se confirma una sola reserva y la otra recibe conflicto |
| RN-05 | Idempotencia | Misma aplicación, clave y solicitud devuelve la respuesta original; una carga distinta con la misma clave se rechaza |
| RN-06 | Precio acordado | Si el importe esperado coincide con el cálculo autorizado, se guarda el precio; de lo contrario se pide una nueva cotización |
| RN-07 | Cancelación | Solo una reserva sin retiro puede cancelarse; cancelar otra vez devuelve el estado cancelado y libera la agenda una sola vez |
| RN-08 | Retiro exclusivo | Solo puede retirarse una reserva vigente si el conductor sigue habilitado y no hay otro alquiler activo para el auto |
| RN-09 | Devolución | Solo un alquiler activo puede finalizarse; repetir la operación no registra una segunda devolución |
| RN-10 | Devolución tardía | Llegar al fin previsto no finaliza el alquiler automáticamente; el operador recibe un conflicto de entrega mientras siga activo |
| RN-11 | Mantenimiento | Registrar un bloqueo de agenda se valida en Alquileres contra reservas y otros bloqueos; no se confirma silenciosamente sobre una reserva existente |
| RN-12 | Propiedad y permisos | Cliente consulta/modifica solo sus reservas; operador administra las permitidas; consumidor accede solo al ámbito asignado |
| RN-13 | Alta laboral y elegibilidad | El alta laboral requiere una acción administrativa autorizada. Nuevos vínculos clínicos, intenciones y primer envío requieren empleado registrado y activo; la baja conserva historia y no cancela turnos automáticamente |
| RN-14 | Datos mínimos para el gimnasio | La lista expone únicamente los campos administrativos acordados y autorizados; excluye datos de clientes, credenciales y datos médicos |
| RN-15 | Uso de membresías | El informe distingue uso informado, no uso informado e información faltante para el período; ausencia de respuesta no se registra como no uso |
| RN-16 | Membresías y gastos | Se distinguen afiliación, uso y costo; se muestran costo por membresía, gastos por empleado y total por período/moneda respaldados por el gimnasio, sin duplicar registros ni convertir datos faltantes en cero |
| RN-17 | Solicitud y turno | Solicitar una revisión no confirma por sí solo un turno ni acredita asistencia; solo una respuesta o conciliación válida puede confirmar el turno |
| RN-18 | Ausencia e incertidumbre | Un resultado desconocido, un timeout o una respuesta inválida no prueban que una persona no tenga turno; el informe conserva esa distinción |
| RN-19 | Repetición y orden | Repetir la misma comunicación no duplica efectos; la regla para mensajes atrasados y modificaciones se acordará y probará antes de integrar |
| RN-20 | Aislamiento de funcionalidades | Una falla del gimnasio o la clínica afecta el flujo de personal correspondiente y no bloquea una reserva de vehículos ni cambia su agenda |

El backend propio implementa las reglas de alquiler RN-01 a RN-12 y su persistencia. RN-13 se aplica mediante alta administrativa y comprobación de empleado activo para nuevas acciones clínicas; la consulta y actualización de evidencia previa admiten empleados inactivos. RN-14 tiene una proyección mínima propia implementada y probada; población y campos externos siguen sujetos a acuerdo. RN-15 a RN-19 y los informes económicos/médicos permanecen pendientes de contratos. RN-20 se conserva como separación de dependencias: Alquileres no consulta gimnasio ni hospital; una falla real de esos proveedores todavía no se ensayó. La cobertura de criterios y las limitaciones están en [BACKLOG](docs/BACKLOG.md), [REQUERIMIENTOS](docs/REQUERIMIENTOS.md) y [ESTADO-IMPLEMENTACION](docs/ESTADO-IMPLEMENTACION.md).

### Ampliación de reglas de personal

- **RN-21:** La indicación de consulta médica se vincula al empleado mediante identidad acordada y evidencia vigente; falta de información no equivale a ausencia de necesidad.
- **RN-22:** El hospital administra el turno. Empleados conserva referencia de solicitud, referencia externa, empleado, estado y evidencia de cambios; cancelaciones y reprogramaciones no borran el historial ni provocan automáticamente otra reserva.

RN-21 y RN-22 permanecen sin implementación externa. RF-19/HU-23 cubren la identificación; RF-15 a RF-17/HU-15 a HU-17 cubren solicitud, seguimiento e informe.

## 6. Ciclo de vida de la reserva

```mermaid
stateDiagram-v2
    [*] --> RESERVED: reservar
    RESERVED --> ACTIVE: registrar retiro
    RESERVED --> CANCELLED: cancelar antes del retiro
    ACTIVE --> COMPLETED: registrar devolución
    CANCELLED --> [*]
    COMPLETED --> [*]
```

**Figura 1.** Transiciones del ciclo de vida de la reserva y el alquiler.

| Estado | Significado |
| --- | --- |
| `RESERVED` | Reserva confirmada, pendiente de retiro |
| `ACTIVE` | Vehículo retirado; alquiler en curso |
| `COMPLETED` | Devolución registrada; alquiler finalizado |
| `CANCELLED` | Reserva cancelada antes del retiro |

`RESERVED` y `ACTIVE` conservan la asignación planificada. `ACTIVE` también impide cualquier otro retiro del mismo auto, aunque haya vencido su fin previsto. El atraso se determina a partir de la fecha prevista y la ausencia de devolución; no genera una transición automática a `COMPLETED`.

## 7. Planificación por hitos

| Identificador | Funcionalidad | Hito |
| --- | --- | --- |
| F-01 | Definir dominio, alcance y arquitectura | Entrega 1 |
| F-02 | Contrato y mock de disponibilidad/reservas conservados como evidencia | Entrega 1 |
| F-03 | Flujo de alquiler propio con persistencia y dependencias necesarias | Backend local implementado y verificado; revisión E2 pendiente |
| F-04 | Empleados y lista propia operativa; acuerdos y publicación para el gimnasio | API local implementada; acuerdo, acceso y prueba conjunta pendientes en E2 |
| F-05 | Completar frontend e integraciones de personal reales | Presentación grupal, pendiente; servicios y retiro/devolución propios ya implementados |
| F-06 | Ampliar ensayos de concurrencia, carga, balanceo, fallas y observabilidad | Evidencia inicial en E2; ampliación en defensa individual |

La entrega 2 requiere al menos un servicio operativo además de la funcionalidad compartida funcionando, almacenamiento real, logs correlacionados y una primera traza distribuida. Incluye D2, D6, D7, D9, D10, D12 y D13, validación de D1/D3/D5 y primera versión de D11, además de actualizar D8 por el cambio de capacidad. El [control de entrega 2](docs/ENTREGA-2.md) identifica qué está diseñado y qué sigue pendiente de implementación y evidencia.

## 8. Integración entre grupos

**Capacidad ofrecida al gimnasio:** lista de empleados de la empresa. El gimnasio administra las membresías y sus costos. Car Cruds recibe o consulta empleados con membresía, costo por membresía, gastos por empleado y totales por período; uso y afiliación se distinguen. Empleados vincula esos datos y el responsable de personal obtiene un informe de uso para controlar beneficios y apoyar el análisis de gastos. La población, los campos, el período, la devolución de información y las condiciones de uso requieren acuerdo. La API propia implementada se identifica como provisional en [la documentación de contratos](docs/contracts/README.md).

**Capacidad consumida de la clínica:** solicitud y consulta de turnos para empleados mediante Turnos para socios 1.0.0. Empleados conserva intención local y evidencia para el informe. Envía `X-API-Key` privada y `Idempotency-Key` persistida, admite recuperación explícita del resultado desconocido y no reenvía solicitudes antiguas sin procedencia idempotente. La elegibilidad activa se comprueba en todo POST que pueda crear; la baja permite consultar evidencia previa. La llamada sale de Empleados. Alta/habilitación de pacientes, URL/clave compartidas, médicos, condiciones económicas y ensayo conjunto siguen pendientes; asistencia y aptitud no se infieren del turno.

Los acuerdos, los estados de información y los escenarios de falla se detallan en [docs/INTEGRACIONES.md](docs/INTEGRACIONES.md). La API de reservas de entrega 1 conserva su mock local. La API real de Alquileres es un artefacto separado y ninguna de ellas constituye la capacidad compartida actual para el gimnasio.

## 9. Referencia histórica de la primera entrega

| Identificador | Resultado esperado |
| --- | --- |
| CE-01 | Alcance y arquitectura documentados, con diagramas de contexto y contenedores |
| CE-02 | Responsabilidades, datos propios y dependencias de los tres servicios identificados |
| CE-03 | D1 y D8 registrados; D3 y D5 disponibles en versión inicial |
| CE-04 | Contrato versionado con operaciones, entradas, respuestas, errores y condiciones de uso |
| CE-05 | Mock ejecutable con consulta, reserva, consulta de estado y cancelación |
| CE-06 | Pruebas de concurrencia e idempotencia que detecten asignaciones duplicadas |
| CE-07 | Instrucciones suficientes para ejecutar y demostrar el contrato localmente |

Estos criterios describen el alcance original de la entrega 1, de tres servicios y capacidad de reservas. La evidencia se conserva en [docs/ENTREGA-1.md](docs/ENTREGA-1.md). El diseño actual añade Empleados, incorpora el balanceador y cambia la capacidad entre grupos; su aceptación y avance se registran por separado en la entrega 2.

## 10. Aspectos por resolver

- Asignación de responsables de componentes y confirmación docente de la ampliación y su relevancia como integración de negocio.
- Revisar con el grupo las tecnologías implementadas y su operación; ampliar las verificaciones exigidas por los ADR.
- Aceptación de las reglas propuestas: días completos, tope de 30 días, moneda y cancelación.
- Condiciones operativas de retiro/devolución y coordinación de cambios administrativos.
- Contratos formales de gimnasio y clínica, identificadores, población compartida, semántica de estados y períodos, credenciales y entornos accesibles: [pendientes de integración](docs/INTEGRACIONES.md).

## 11. Glosario

| Término | Definición |
| --- | --- |
| Flota | Conjunto de vehículos que la concesionaria administra para alquiler |
| Reserva | Asignación de un auto a un cliente para un período, pendiente de retiro |
| Alquiler activo | Operación iniciada con el retiro del auto y pendiente de devolución |
| Idempotencia | Propiedad que permite repetir una solicitud identificada sin duplicar su efecto |
| Mock | Simulación ejecutable del contrato mediante datos de demostración |
| Empleado activo | Empleado registrado habilitado para nuevas vinculaciones, intenciones y primer envío de turno; su baja conserva la historia |
| Empleado | Persona con una relación laboral registrada por la empresa |
| Uso informado | Evidencia comunicada por el gimnasio para un período y una persona identificados |
| Turno confirmado | Turno cuya existencia se verificó mediante una respuesta válida del proveedor |
| Estado desconocido | Información insuficiente para afirmar un resultado positivo o negativo |

## 12. Organización de la especificación

- [Épicas e historias](docs/BACKLOG.md): valor de negocio, criterios Dado/Cuando/Entonces, prioridades y dependencias.
- [Requerimientos](docs/REQUERIMIENTOS.md): RF/RNF, trazabilidad a reglas e historias y validación prevista.
- [Arquitectura](docs/ARCHITECTURE.md) y [ADR](docs/adr/README.md): responsabilidades, estilos internos, patrones y consecuencias.
- [Integraciones](docs/INTEGRACIONES.md): alcance confirmado, propuestas internas y acuerdos externos pendientes.
- [Entrega 2](docs/ENTREGA-2.md): relación con el enunciado, secuencia de trabajo y evidencia faltante.

## Autenticación implementada

El registro inicia una sesión real con JWT Ed25519 de 15 minutos y refresh rotativo en PostgreSQL. Gateway y servicios verifican la identidad. El alta de vehículos exige rol autorizado y patente única en MongoDB. Consultar el flujo, las variables, la compatibilidad y el guion de defensa en [Seguridad y autenticación](docs/SEGURIDAD-AUTENTICACION.md).
