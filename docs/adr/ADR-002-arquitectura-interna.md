# ADR-002 — Arquitectura interna y patrones de diseño

> **Verificación académica — 07/12/2026:** los dos estilos se reconocen en el código así. **Capas**, en Clientes, por paquetes con dependencia descendente: `services/customers/presentation` importa `business`; `data` implementa los repositorios de `business`, y ningún archivo de producción de `business` importa HTTP ni SQL. En Flota las capas están en un único paquete Go, separadas por archivo (`http.go` → `service.go` → `mongo.go`, `solr.go`, `cache.go`), sin una frontera verificada por el compilador. **Hexagonal**, en Alquileres y Empleados: `domain` no importa paquetes de infraestructura, `application` depende sólo de `domain` y de sus puertos, y los adaptadores están en `adapters/` (`httpapi`, `postgres`, `dependencies`, `messaging`, `clinic`). Las carpetas `services/*/src/` contienen sólo marcadores `.gitkeep` de la estructura inicial de la entrega 1 y no tienen código. Ver [matriz de cumplimiento](../CUMPLIMIENTO-ENUNCIADO.md).

> **Alcance del Circuit Breaker — 09/12/2026:** la tabla de patrones (sección 2) preveía un Circuit Breaker para las operaciones dependientes de Clínica y las validaciones HTTP, y el avance del 14 de octubre lo registraba sin implementar. El 9 de noviembre se implementó **solo en la caché de Flota** ([breaker.go](../../services/fleet/breaker.go): cinco fallas consecutivas lo abren por 2 s; ver [D10](ADR-010-resiliencia.md)). Las llamadas al Hospital se protegen con timeout de 100 ms a 5 s, ocho llamadas simultáneas, un intento por acción explícita y espera durable ([ADR-019](ADR-019-consumo-turnos-socios.md)). Las validaciones de Alquileres hacia Clientes y Flota se protegen con un deadline de 1 s por llamada dentro del presupuesto de 5 s de la confirmación ([D5](ADR-016-comunicacion-v2.md)). Ninguna de esas dos tiene Circuit Breaker. La tabla original se conserva como propuesta de la fecha.

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D2: arquitectura interna |
| Versión documental | 0.4 |
| Fecha | 9 de diciembre de 2026 (alcance del Circuit Breaker) |
| Estado | Estilos implementados y verificados en el código (07/12/2026); Circuit Breaker solo en la caché de Flota |
| Hito | Entrega 2 — 23 de octubre de 2026 |

## 1. Contexto

El teórico 8 distingue estilo arquitectónico, patrón de diseño, modelo de dominio y framework. La organización debe proteger las reglas de reserva y el modelo administrativo de los detalles de persistencia y proveedores. Clientes y Flota presentan principalmente gestión y lectura de perfiles o fichas.

## 2. Decisión

| Servicio | Estilo propuesto | Dependencias previstas y justificación |
| --- | --- | --- |
| Alquileres | Hexagonal | Casos de uso y reglas de período, precio y estados expresan puertos de repositorio, Clientes, Flota y eventos; adaptadores HTTP, persistencia y mensajería dependen de esos puertos |
| Empleados | Hexagonal | Casos de uso de personal e informes expresan puertos de repositorio y proveedor clínico; la traducción del contrato externo queda en un adaptador |
| Clientes | Capas | Controlador HTTP → servicio de aplicación → repositorio; separa validación de conductor y acceso a datos |
| Flota | Capas | Controlador → servicio → repositorios de catálogo/búsqueda; adaptadores de índice y caché encapsulan detalles técnicos |

En los servicios hexagonales, el núcleo no importa framework HTTP, driver de base ni tipos del proveedor. Un handler es un adaptador de entrada; una interfaz de persistencia o de Clínica es un puerto de salida. Alquileres no conserva un puerto de proveedor clínico: esa responsabilidad pertenece a Empleados.

### Patrones concretos

| Patrón | Aplicación prevista | Variación o problema que protege |
| --- | --- | --- |
| Repository | Persistencia por servicio; interfaz de catálogo en Flota y puertos de repositorio en Alquileres/Empleados | Sustituir almacén o usar un falso en unitarios sin exponer consultas del motor |
| Adapter | HTTP de entrada, almacenamiento, Solr y traducción de Clínica | Evitar que protocolos y modelos externos determinen las reglas internas |
| Inyección de dependencias | Ensamblado explícito al iniciar cada servicio, mediante constructores | Seleccionar adaptadores reales/de prueba; mantener dependencias visibles |
| Transactional Outbox | Cambios de Flota y finalización de alquiler | Conservar la intención de publicar junto al cambio durable |
| Idempotent Consumer | Historial de Clientes e indexador | Evitar repetir efectos de mensajes duplicados o desordenados |
| Cache-aside | Fichas de Flota en Redis | Optimizar lecturas repetidas conservando MongoDB como fuente |
| Circuit Breaker | Operaciones dependientes de Clínica y validaciones HTTP | Limitar espera y propagación de una caída, junto con timeout |

Estos patrones no constituyen siete estilos arquitectónicos. Capas y Hexagonal son los dos estilos diferentes propuestos; su aplicación reconocible se verificará en las dependencias del código, no en nombres de carpetas.

## 3. Alternativas consideradas

Capas para todo reduce estructura, pero facilita filtrar detalles de Clínica a informes y reglas de reserva. Hexagonal para todo agrega interfaces y mapeos donde las capas ya resultan claras. CQRS completo, Event Sourcing y programación reactiva no se proponen inicialmente: no hay mediciones ni necesidad de reconstrucción que justifiquen sus costos. Un índice derivado por eventos no implica Event Sourcing.

## 4. Consecuencias y validación

Se aceptan interfaces y conversiones en las fronteras que cambian. DI no garantiza por sí sola el aislamiento. Revisar imports/dependencias, mantener reglas fuera de controladores y comprobar casos de uso con falsos; probar adaptadores contra dependencias reales y contrato clínico una vez publicado. La implementación vigente y su validación parcial se registran en la sección de avance.

## Avance de implementación — 14 de octubre de 2026

Clientes y Flota aplican Capas; Alquileres y Empleados aplican Hexagonal, con núcleo ajeno a HTTP/SQL/SDK y ensamblado por constructores. Los adaptadores propios se probaron contra dependencias reales; los puertos de clínica y membresías todavía no tienen adaptadores externos. Outbox, consumidor idempotente y cache-aside están implementados. Circuit Breaker permanece previsto, sin implementación. La evidencia se registra en [ESTADO-IMPLEMENTACION](../ESTADO-IMPLEMENTACION.md).

## 5. Referencias e historial

Material en `clases.zip`: `teoria/08-estilos-arquitectura-backend.md`, `practica/clase-2-mongodb-repository-pattern.md`, `practica/clase-3-cache.md` y `practica/clase-5-solr.md`. [D1 vigente](ADR-014-limites-servicios-v2.md).

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.2 | 10 de octubre de 2026 | Primera propuesta de estilos y patrones para cuatro servicios |
| 0.3 | 14 de octubre de 2026 | Implementación propia, evidencia local y pendientes registrados |
| 0.4 | 9 de diciembre de 2026 | Verificación académica de los estilos (07/12) y alcance real del Circuit Breaker |
