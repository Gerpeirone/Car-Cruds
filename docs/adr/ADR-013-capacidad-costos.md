# ADR-013 — Capacidad observada y estimación de costos

> **Auditoría final — 07/12/2026:** con `GATEWAY_MAX_IN_FLIGHT=64` y 128 trabajadores sobre disponibilidad, 22.143 de 38.674 respuestas fueron 503 de admisión del gateway, sin errores de transporte (1098 éxitos/s). Con 256, en el entorno aislado, el rendimiento útil subió a 1502/s y la presión pasó a Alquileres (25 errores de dependencia). Se corrigió además una cascada de deadlocks en reservas concurrentes del mismo vehículo; ver [auditoría final](../AUDITORIA-FINAL.md).

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D13: capacidad y costos |
| Versión documental | 0.8 |
| Fecha | 9 de diciembre de 2026 (datos requeridos para el costo de Azure); resultados de la auditoría final del 7 de diciembre |
| Estado | Límites medidos en laboratorio (admisión del gateway, dependencia de Alquileres y cupo de lectura de Flota); capacidad y costo en Azure sin medir: los datos necesarios se enumeran en la revisión del 9 de diciembre |
| Hito | Entrega 2 — 23 de octubre de 2026 |

## 1. Contexto y decisión

D13 requiere resultados de carga, identificación del límite principal, alternativa de escalado y estimación de costos en la entrega 2. Se registra una primera medición del flujo operativo de disponibilidad y se conserva el plan de ampliar escenarios. La defensa individual no posterga estos cuatro resultados.

La prueba utilizó `cmd/load`, Go 1.26.1, Docker con 12 CPU lógicas y 7,61 GiB de memoria disponible, dos réplicas de Flota y dos autos activos del conjunto ficticio. Generador y sistema comparten la máquina. La revisión de código es `7f5c52b02d1418d7ac37d26644fe237115f079b2`; el informe indica árbol modificado por documentación, scripts y evidencia en preparación. El código ejecutado y la configuración del entorno corresponden a esa revisión.

Se envió `GET /v1/availability` por gateway con identidad de cliente, para un auto y período constantes. El modelo es de **carga cerrada**: cada trabajador envía la siguiente solicitud cuando termina la anterior, sin pausa. Cada etapa solicita cinco segundos; el tiempo informado incluye terminar las solicitudes en curso. No es una tasa de llegada independiente del tiempo de respuesta.

## 2. Resultados reales

Fuentes: [load-availability.json](../evidence/load-availability.json) y [load-resource-samples.json](../evidence/load-resource-samples.json).

| Concurrencia | HTTP 200 | HTTP 503 | Éxitos/s | p95 total (ms) | p95 de éxitos (ms) |
| --- | ---: | ---: | ---: | ---: | ---: |
| 1 | 757 | 0 | 151,21 | 9,926 | 9,926 |
| 8 | 4205 | 0 | 839,23 | 16,963 | 16,963 |
| 32 | 4502 | 0 | 897,86 | 76,127 | 76,127 |
| 64 | 7418 | 0 | 1471,16 | 80,522 | 80,522 |
| 128 | 4654 | 9982 | 916,97 | 137,901 | 171,408 |

No se registraron errores de transporte ni JSON inválido. Con 128 trabajadores, **68,2 %** de respuestas fueron `503`. La tasa total de esa etapa incluye rechazos rápidos y no debe presentarse como rendimiento útil. Los percentiles generales también incluyen rechazos; por eso se informa por separado el p95 de los éxitos.

### Límite principal observado

El primer límite explícito observado es la admisión de **64 solicitudes simultáneas del gateway**, que protege los servicios mediante un bulkhead. Es un límite configurado y una respuesta de protección; este ensayo no identifica la capacidad máxima de PostgreSQL, MongoDB o Flota.

Las muestras de CPU incluyen picos aproximados de gateway 195 %, Alquileres 220 %, MongoDB 141 % y réplicas Flota 110/107 %. Son muestras de utilización multicore, no promedios sostenidos ni prueba causal de un cuello de botella. Generador y servidor compiten por recursos; la duración breve, el calentamiento mínimo y un único auto/período limitan la representatividad.

### Alternativa de escalado

Evaluar una segunda réplica de gateway detrás de un balanceador o ajustar su admisión junto con los pools y límites de sus dependencias. La admisión se configura con `GATEWAY_MAX_IN_FLIGHT` (por defecto 64, el valor medido), de modo que la variación puede ensayarse sin recompilar. Se debe comparar una sola modificación por ensayo y observar latencias, éxito útil, CPU y conexiones. Aumentar el límite sin comprobar capacidad downstream puede trasladar la saturación y empeorar la respuesta. Esta alternativa está justificada por el límite encontrado; su mejora todavía no se midió.

### Corrección de retención de conexiones en reservas — 15 de octubre

La carga histórica medida no incluye `POST /v1/reservations`. En la revisión `1275260`, la creación abría una transacción PostgreSQL y tomaba el bloqueo de idempotencia antes de consultar Clientes y Flota. La conexión quedaba retenida durante ambas llamadas; con un pool de 20 conexiones, dependencias lentas podían agotar la capacidad aun sin contención sobre el mismo auto.

La corrección implementa tres pasos: consulta breve de idempotencia; validación de Clientes y Flota sin transacción abierta; transacción corta que toma el bloqueo, vuelve a verificar la clave e inserta agenda, reserva y respuesta. La exclusión `rental_no_overlap` y la respuesta durable se conservan. Si otra solicitud confirma durante una validación que falla, una segunda lectura permite recuperar su respuesta. Una falla técnica sin respuesta durable no consume la clave.

El costo es una lectura adicional para intenciones nuevas y posibles validaciones remotas duplicadas entre solicitudes simultáneas de la misma clave; solo una confirma. Se agregaron unitarios y pruebas PostgreSQL con pool de una conexión y doce solicitudes de la misma clave. Ambas regresiones aprobaron con dependencias reales en la [CI sobre a94fb36](https://github.com/Gerpeirone/Car-Cruds/actions/runs/38777541873), sin omisiones. No se atribuye una mejora de solicitudes/s ni de p95 sin repetir una carga de reservas antes y después del cambio.

## 3. Estimación de laboratorio cloud

Consulta de precios: **14 de octubre de 2026**. Se considera Linux/Unix con IPv4 pública en Amazon Lightsail, una VM y todos los componentes propios dentro de ella. La región definitiva se seleccionará con el grupo; la transferencia incluida debe verificarse para esa región. No hay despliegue ni contratación cloud realizada.

| Configuración | Memoria | vCPU | SSD incluido | Transferencia anunciada | Precio base mensual |
| --- | ---: | ---: | ---: | ---: | ---: |
| Base de laboratorio | 8 GB | 2 | 160 GB | 5 TB | USD 44 |
| Alternativa vertical | 16 GB | 4 | 320 GB | 6 TB | USD 84 |

Los paquetes y precios se obtuvieron de [AWS: paquetes Lightsail](https://docs.aws.amazon.com/lightsail/latest/userguide/amazon-lightsail-bundles.html). Son precios base del paquete, con almacenamiento y transferencia incluidos sujetos a las condiciones/región del proveedor. Se excluyen respaldos/snapshots, transferencia excedente, impuestos, servicios externos y operación. La estimación no asigna una tarifa al gimnasio ni al hospital.

Lightsail utiliza capacidad de CPU con ráfagas y una línea base propia del paquete; debe contemplarse para cargas sostenidas. [AWS: rendimiento base de CPU](https://docs.aws.amazon.com/lightsail/latest/userguide/baseline-cpu-performance.html). El entorno local de 12 CPU lógicas no equivale a una VM de 2 o 4 vCPU: no se extrapolan sus solicitudes/s ni sus SLO a estos paquetes.

Una VM única constituye un laboratorio económico, con puntos únicos de falla y sin alta disponibilidad. El uso real de memoria, almacenamiento, respaldos y carga deberá comprobarse antes de seleccionar el paquete. La alternativa de USD 84 es una opción de recursos; no es una mejora de rendimiento verificada.

## 4. Validación pendiente y plan de ampliación

Esta medición inicial cubre los cuatro resultados solicitados por D13 con límites explícitos. No acredita un SLO sostenido, capacidad máxima del sistema ni escalabilidad cloud. Se deben repetir etapas más largas con calentamiento, mezcla de lecturas/escrituras, mayor volumen de datos, generador separado y una variación controlada de admisión o réplicas.

El [ensayo sostenido](../ENSAYO-CARGA-SOSTENIDA.md) automatiza una comparación de caché fría, caliente y fallback con igual concurrencia/duración, y mantiene 30 segundos de tráfico de búsqueda mientras el recorrido integrado mide alta, actualización y baja en Solr. La CI usa diez segundos por fase como regresión; la evidencia para defensa utiliza treinta. Los resultados no se incorporan a esta decisión hasta que una ejecución real termine correctamente y se revise su resumen.

La comparación de fichas caliente/fallback sobre backend posterior está registrada en [D7](ADR-007-cache.md); muestra reducción de accesos, con latencia no uniforme. No sustituye la carga de disponibilidad ni una línea base sin dependencia Redis.

También se ampliarán:

- Fichas sin caché, con caché fría y caliente: latencias, llamadas a MongoDB, hit rate y recursos comparables.
- Una y dos réplicas: distribución, rendimiento útil y efecto sobre dependencias comunes.
- Búsqueda y cambios simultáneos: frescura desde commit y backlog.
- Reservas y contención: conflictos esperados, ausencia de duplicados y tiempo de respuesta.
- Broker detenido/recuperado: conservación de outbox y aplicación eventual.
- Clínica y gimnasio: solo con contratos y coordinación; no se carga a otro equipo sin acuerdo.

Un simulador local, si se utiliza, se identificará como tal y no acreditará integración con el proveedor real. Las mejoras porcentuales se registrarán únicamente después de ejecutar comparaciones equivalentes.

## Revisión — 7 de diciembre de 2026: resultados actualizados, límites y costos

**Contexto.** Las secciones 2 a 4 registran la medición de octubre y un plan de ampliación. La [auditoría final](../AUDITORIA-FINAL.md) ejecutó ese plan en el entorno aislado `cc-final-audit-20261207`, sobre la revisión `c3b50af` más la corrección de la agenda. El equipo era Windows 11 con Docker Desktop: 22 CPU lógicas y 15,42 GiB asignados, informados por `docker info` el mismo día. El generador de carga compartía el equipo con el sistema. El modelo de carga es cerrado, como en la sección 1.

**Resultados.**

| Escenario | Resultado medido | Evidencia |
| --- | --- | --- |
| `GET /v1/availability`, admisión 64 | 32 trabajadores: 1213 éxitos/s, p95 53,7 ms. 64: 1354/s, p95 85,2 ms. 128: 1098 éxitos/s y 22.143 rechazos 503 del gateway | [límite 64](../evidence/auditoria-final-2026-12-07/aislado-bulkhead-limite64.json) |
| Misma ruta, admisión 256 | 64 trabajadores: 1324/s. 128: 1502 éxitos/s, p95 159 ms; 25 respuestas 503 `DEPENDENCY_UNAVAILABLE` de Alquileres sobre 22.623 | [límite 256](../evidence/auditoria-final-2026-12-07/aislado-bulkhead-limite256.json) |
| Ficha de vehículo, Redis activo y detenido, 1 a 64 trabajadores | Con Redis: hasta 2768/s, sin errores. Sin Redis: hasta 2246/s; a 64 trabajadores, 3 respuestas `503 SOURCE_BUSY` sobre 31.851 | [activo](../evidence/auditoria-final-2026-12-07/aislado-ficha-redis-activo.json), [detenido](../evidence/auditoria-final-2026-12-07/aislado-ficha-redis-detenido.json) |
| Caché caliente, fría y deshabilitada, 20 s y 8 trabajadores | Lecturas de fichas a MongoDB: 0/s en caliente frente a ≈ 1494/s deshabilitada; rendimiento +7,6 % con p95 similar | [comparación](../evidence/auditoria-final-2026-12-07/aislado-cache-fria-caliente-deshabilitada.json) |
| 32 reservas simultáneas por vehículo, 10 rondas | Antes de la corrección de D4: 64 de 640 respuestas 503. Después: 0 en 960 en el aislado y 0 en 480 en vivo | [auditoría §15](../AUDITORIA-FINAL.md#15-correcciones-autorizadas-del-7-de-diciembre) |

**Límites identificados.**

1. **Principal:** la admisión del gateway (`GATEWAY_MAX_IN_FLIGHT=64`) es el primer límite. Es un rechazo de protección rápido, sin errores de transporte.
2. **Siguiente:** con admisión 256, la presión pasa a Alquileres (validaciones remotas y pool de PostgreSQL) y aparecen errores de dependencia. Subir la admisión sin ampliar Alquileres traslada la saturación.
3. **Lecturas sin caché:** el cupo de 32 lecturas concurrentes a MongoDB por réplica de Flota rechaza en raras ocasiones cuando Redis está caído (D10).

**Alternativas de escalado.**

| Alternativa | Estado |
| --- | --- |
| Admisión 256 en el gateway | Medida: +37 % de éxitos/s a 128 trabajadores (1098 → 1502), con 25 errores de Alquileres. No se adopta sin ampliar antes Alquileres |
| Segunda réplica de Alquileres detrás del balanceador, más pool | Sin medir. Es la alternativa indicada por el siguiente límite; requiere repetir la carga de reservas |
| Segunda réplica del gateway | Sin medir. Elimina un punto único de falla, pero no la presión sobre Alquileres |
| VM con más vCPU y memoria | Sin medir en la nube |

**Costos: estimación anterior y despliegue real.** La sección 3 es una **estimación de AWS Lightsail** consultada el 14 de octubre de 2026 y sin contratación. Se conserva como antecedente. El despliegue real es una **VM de Azure** (`vm-carcruds`, Ubuntu 24.04) que ejecuta `main` `309a443` desde el 11 de noviembre ([DESPLIEGUE](../DESPLIEGUE.md)). Su SKU, región, vCPU, memoria y costo mensual no están registrados en el repositorio. Esta revisión no les asigna precio: el equipo debe leer el SKU en el portal y consultar la tarifa vigente en la calculadora de Azure, con fecha. Tampoco se midió capacidad en Azure. Las cifras de laboratorio de 22 CPU no se extrapolan a la VM.

## Revisión — 9 de diciembre de 2026: información pendiente para el costo real

**Aclaración sobre la sección 4.** El párrafo que posterga los resultados se refiere solo al [ensayo sostenido](../ENSAYO-CARGA-SOSTENIDA.md), que sigue sin una ejecución completa registrada. Los resultados de carga vigentes son los de la revisión del 7 de diciembre, obtenidos con `cmd/load` y otros procedimientos de la auditoría final.

**Costo de Azure.** D13 exige una estimación de costos. La única estimación registrada es la de AWS Lightsail (sección 3), que corresponde a otra plataforma y a un despliegue que no se contrató. Para estimar el costo de la VM real se necesita la siguiente información verificable. No se registra ningún valor hasta obtenerla.

| Dato | Fuente | Uso en la estimación |
| --- | --- | --- |
| Tamaño (SKU) de `vm-carcruds`, vCPU y memoria | Portal de Azure, propiedades de la VM | Precio por hora y comparación con los recursos del laboratorio |
| Región | Portal de Azure | Las tarifas varían por región |
| Modelo de facturación: pago por uso, instancia reservada, plan de ahorro o créditos de suscripción educativa | Suscripción y facturación | Precio efectivo; con créditos, consumo de crédito y no gasto |
| Disco del sistema y discos de datos: tipo y tamaño | Portal de Azure, discos de la VM | Costo mensual de almacenamiento, que no se incluye en el precio de la VM |
| IP pública: estática o dinámica, SKU | Portal de Azure, recurso de IP | Cargo mensual de la dirección |
| Transferencia saliente mensual estimada o medida | Métricas de red de la VM | Cargo por egreso, si supera lo incluido |
| Respaldos o snapshots, si existen | Portal de Azure | Almacenamiento adicional |
| Horas encendida por mes | Operación del equipo | Costo real cuando la VM no está encendida todo el mes |
| Fecha y fuente del precio: Calculadora de precios de Azure o Cost Management con el gasto real | Consulta del equipo | Trazabilidad del valor registrado |

Con esos datos, la estimación debe incluir costo mensual total, fecha de consulta y exclusiones, como en la sección 3. Una medición de capacidad en la VM, si se realiza, debe registrarse separada de las cifras de laboratorio.

## 5. Referencias e historial

[Enunciado](../../Enunciado%20TP%20Final.md), D13 y sección 6.3. Material en `clases.zip`: teoría 03, 05 y 06; práctica 07. [D7](ADR-007-cache.md), [D11](ADR-011-observabilidad.md) y [D12](ADR-012-balanceo-carga.md).

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.2 | 10 de octubre de 2026 | Plan inicial de medición y costos |
| 0.3 | 14 de octubre de 2026 | Resultados locales, límite de admisión, alternativa y estimación AWS con supuestos |
| 0.4 | 15 de octubre de 2026 | Admisión configurable y límite conocido de conexiones en la creación de reservas |
| 0.5 | 15 de octubre de 2026 | Validación remota fuera de la transacción, revalidación idempotente y pruebas de regresión |
| 0.6 | 10 de noviembre de 2026 | Procedimiento automatizado para caché sostenida y frescura de Solr bajo carga |
| 0.7 | 7 de diciembre de 2026 | Resultados de la auditoría final, límites medidos, alternativas y distinción entre la estimación de AWS y la VM real de Azure |
| 0.8 | 9 de diciembre de 2026 | Aclaración sobre el ensayo sostenido y datos reales requeridos para estimar el costo de Azure |
