# Registro de decisiones arquitectónicas

> **Revisión — 09/12/2026:** auditoría documental previa a la defensa. [ADR-024](ADR-024-consumo-turnos-ampliado.md) reemplaza parcialmente a ADR-019 en D9. Se restauró el registro retirado [ADR-018 — alta del gimnasio](ADR-018-alta-gimnasio.md), eliminado el 22/10/2026, cuyo número se reutilizó. Se actualizaron notas, metadatos e historial de D2, D5, D6, D7, D8, D11, D12 y D13 sin modificar sus decisiones.

> **Revisión — 07/12/2026:** la tabla de decisiones vigentes refleja la [auditoría final](../AUDITORIA-FINAL.md) y la [matriz de cumplimiento del enunciado](../CUMPLIMIENTO-ENUNCIADO.md). Se actualizaron D4 (agenda por vehículo), D5 (reintentos diferidos del historial), D10 (cupo de lectura de Flota), D11 (objetivos y alertas) y D13 (límites medidos y costos). El estado al 8 de noviembre se conserva en el historial de Git.

> **Revisión — 08/11/2026:** ADR-018 y ADR-019 están integrados en `main`; la [revisión actual](../REVISION-E2-2026-11-08.md) registra dependencias reales, contrato hospitalario y traza. Los resultados históricos se conservan; [pendientes](../PENDIENTES-E2.md) distingue CI, acuerdos externos y ampliaciones de presentación.

| Campo | Valor |
| --- | --- |
| Versión documental | 0.7 |
| Fecha de revisión | 9 de diciembre de 2026 |
| Estado | D1–D13 con evidencia local vigente; operación conjunta con Gimnasio y Hospital, CI de la rama y actualización de Azure pendientes |

El número ADR identifica el registro histórico; **D1–D13** identifica la decisión obligatoria del enunciado. Un reemplazo utiliza un archivo nuevo y conserva el anterior. Implementación propia, evidencia local y acuerdo externo son estados diferentes; no se atribuye aprobación a ninguno por la existencia del documento.

## Decisiones vigentes

| Decisión | Registro | Estado y límite principal |
| --- | --- | --- |
| D1: límites | [ADR-018](ADR-018-empleados-sin-candidatos.md), conserva fronteras de ADR-014; [ADR-023](ADR-023-retirada-licencias.md) | Cuatro propietarios; Empleados sin candidatos; Clientes sin licencias de conducir (cambio de alcance sin aprobación docente registrada) |
| D2: arquitectura interna | [ADR-002](ADR-002-arquitectura-interna.md) | Capas (Clientes por paquetes; Flota por archivos de un paquete) y Hexagonal (Alquileres, Empleados); Circuit Breaker solo en la caché de Flota |
| D3: persistencia | [ADR-018](ADR-018-empleados-sin-candidatos.md), conserva motores de ADR-015; [ADR-023](ADR-023-retirada-licencias.md) | PostgreSQL por servicio y MongoDB para Flota; columnas históricas conservadas |
| D4: consistencia | [ADR-004](ADR-004-consistencia-concurrencia.md) | Exclusión GiST, idempotencia durable y serialización por vehículo; 0 respuestas 503 en 480 reservas concurrentes en vivo |
| D5: comunicación | [ADR-016](ADR-016-comunicacion-v2.md), alcance ADR-018 y consumo ADR-019 | HTTP con plazos, outbox/inbox, reintentos diferidos, cola de fallidos con motivo y reproceso |
| D6: búsqueda | [ADR-006](ADR-006-busqueda.md) | Paginación, filtros y orden verificados; frescura ≤ 1,32 s bajo carga; índice sombra no implementado |
| D7: caché | [ADR-007](ADR-007-cache.md) | Comparación fría, caliente y deshabilitada: sin lecturas de fichas a MongoDB en caliente |
| D8: capacidad propia | [ADR-017](ADR-017-contrato-empleados.md) y revisión de alcance ADR-018 | API 0.5.0 publicada en Azure; aceptación desde el backend de Gimnasio pendiente |
| D9: consumo | [ADR-024](ADR-024-consumo-turnos-ampliado.md), que conserva lo restante de [ADR-019](ADR-019-consumo-turnos-socios.md) y el alcance ADR-018 | Turnos para socios 1.0.0: turnos, catálogo de médicos y facturación; `OUTSIDE_SCHEDULE` como rechazo; test de contrato en CI contra el código fijado del proveedor (`c0b65f4`); turno real del 10/11; ensayo de caída conjunto pendiente |
| D10: resiliencia | [ADR-010](ADR-010-resiliencia.md), complemento ADR-019 | Deadlines, bulkheads, circuit breaker de caché, outbox y reintentos diferidos; cupo `SOURCE_BUSY` conservado y justificado |
| D11: observabilidad | [ADR-011](ADR-011-observabilidad.md), complemento ADR-019 | Logs, métricas, trazas, tablero y nueve alertas; objetivos de servicio definidos; sin canal de notificación por decisión |
| D12: balanceo | [ADR-012](ADR-012-balanceo-carga.md) | NGINX con detección pasiva y DNS dinámico; distribución por réplica visible en Grafana |
| D13: capacidad/costos | [ADR-013](ADR-013-capacidad-costos.md) | Límites medidos: admisión del gateway y luego Alquileres; costo y capacidad de la VM de Azure sin registrar |

D4 no integra el listado específico de ADR de entrega 2, pero es obligatoria en el proyecto final y ya cuenta con implementación propia. [ESTADO-IMPLEMENTACION](../ESTADO-IMPLEMENTACION.md) concentra evidencia y límites; [ENTREGA-2](../ENTREGA-2.md) vincula las decisiones con el hito.

## Propuestas para entrega 3

| Registro | Alcance | Estado |
| --- | --- | --- |
| [ADR-020](ADR-020-frontend-alquiler.md) | SPA del alquiler, acceso de laboratorio y consumo por gateway | Implementado en la entrega 3 (PR #8); build, pruebas locales y revisión en navegador (9 de noviembre) aprobados; publicado en Azure el 11 de noviembre ([DESPLIEGUE](../DESPLIEGUE.md)) |

## Panel del operador

[ADR-021](ADR-021-panel-operador.md) documenta F3-02 y la proyección de sesión del gateway. Implementado en la entrega 3 (PR #8), con revisión en navegador completada el 9 de noviembre; aceptación del equipo pendiente.

## Registros reemplazados

| Registro histórico | Sucesor | Motivo |
| --- | --- | --- |
| [ADR-001](ADR-001-limites-de-servicios.md) | ADR-014 | Incorporación de Empleados |
| [ADR-003](ADR-003-persistencia.md) | ADR-015 | Persistencia del nuevo propietario |
| [ADR-005](ADR-005-comunicacion.md) | ADR-016 | Integración de personal separada de Alquileres |
| [ADR-008](ADR-008-contrato-propio.md) | ADR-017 | Lista de empleados como capacidad para el gimnasio |
| [ADR-014](ADR-014-limites-servicios-v2.md) | ADR-018 en el alcance de personal | Retirada de candidatos; se conservan cuatro servicios y sus otras fronteras |
| [ADR-015](ADR-015-persistencia-v2.md) | ADR-018 en el alcance de personal | Conservación histórica sin API activa; motores y propiedad de datos sin cambios |
| [ADR-009](ADR-009-consumo-clinica.md) | ADR-019 | Consumo del contrato oficial Turnos para socios con autenticación e idempotencia; se conserva la API observada anterior como historia |
| [ADR-019](ADR-019-consumo-turnos-socios.md) | ADR-024, en forma parcial | Incorporación de catálogo de médicos y facturación, antes diferidos; rechazo `OUTSIDE_SCHEDULE`; contrato administrativo clínico 0.4.0. Se conservan idempotencia, recuperación y elegibilidad |

## Registros retirados

| Registro | Fecha | Situación |
| --- | --- | --- |
| [ADR-018 — Consumo del alta de empleados del gimnasio](ADR-018-alta-gimnasio.md) | 22 de octubre de 2026 | Registrado en `aae1f8e` y retirado el mismo día en `b651893`, junto con su implementación, por solicitud del responsable del proyecto. El archivo se había eliminado y se restauró el 09/12/2026 como historia. Su número se reutilizó para [ADR-018 — Empleados sin candidatos](ADR-018-empleados-sin-candidatos.md), el registro vigente |

El mock y contrato históricos se conservan. Los acuerdos externos del gimnasio de Pablo y hospital de Octi están pendientes en [INTEGRACIONES](../INTEGRACIONES.md); las referencias a Clínica identifican ese hospital.

- [ADR-022 Autenticación JWT](ADR-022-autenticacion-jwt.md).

[ADR-023 — Retirada de licencias](ADR-023-retirada-licencias.md) revisa el alcance de Clientes y Alquileres y conserva datos históricos. Sustituye únicamente las menciones de licencia de ADR-001/003/014/015.
