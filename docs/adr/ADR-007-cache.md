# ADR-007 — Caché de fichas de Flota

> **Auditoría final — 07/12/2026:** comparación por gateway de caché fría, caliente y deshabilitada (`REDIS_ADDR` vacío) con 200 fichas y concurrencia 8: la caché caliente redujo las lecturas de Flota a MongoDB de ~1494/s a 0 y aumentó el rendimiento 7,6 %, con p95 similar (8,96 frente a 9,43 ms). El impacto observable en el laboratorio es la descarga de la fuente, no la latencia; ver [auditoría final](../AUDITORIA-FINAL.md).

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D7: caché |
| Versión documental | 0.5 |
| Fecha | 9 de diciembre de 2026 (registro de las comparaciones del 10 de noviembre y del 7 de diciembre) |
| Estado | Cache-aside versionado implementado; comparación fría, caliente y deshabilitada medida en laboratorio: reducción de lecturas a la fuente demostrada, sin mejora uniforme de latencia |
| Hito | Entrega 2 — 23 de octubre de 2026 |

## 1. Contexto

Las fichas públicas de autos pueden consultarse repetidamente. La necesidad observable y la mejora aún deben medirse; incorporar caché no acredita por sí solo el requisito académico. La tarifa final y la agenda son datos críticos que deben validarse en sus fuentes.

## 2. Decisión

Se propone Redis como caché distribuida compartida por las dos réplicas de Flota, con patrón **cache-aside**. Ante hit vigente, la lectura exploratoria usa la ficha; ante miss, expiración o expulsión, Flota consulta MongoDB y puede poblar la caché. Se propone una abstracción/decorador que preserve la interfaz de lectura.

La clave incluirá identificador de vehículo, versión de formato y toda dimensión que cambie la respuesta. Se evitarán datos personalizados. El TTL configurado de 60 segundos acota la vigencia de las fichas; no acredita una mejora de rendimiento ni garantiza consistencia instantánea.

Al modificar, primero se confirma la fuente y luego se invalida la clave. Se requiere tratar la carrera entre un lector anterior y la invalidación, mediante una estrategia de versión y actualización condicional por definir y probar. El TTL limita vigencia temporal, pero no resuelve por sí solo todas las carreras.

La lectura autoritativa utilizada por Alquileres al confirmar accede a la fuente y omite Redis incluso si una entrada sigue vigente. La disponibilidad temporal pertenece a Alquileres y no se cachea para autorizar reservas. Los informes de personal tampoco dependen de esta caché.

Ante Redis lento o caído se limita la espera y se intenta la fuente con concurrencia acotada. Si la fuente no admite la carga, se informa degradación o indisponibilidad controlada; no se provoca una cascada por fallback ilimitado. Los errores de caché se miden separados de misses.

Redis tiene una capacidad máxima configurada de 64 MiB y expulsión volatile-lru. La defensa adicional de una clave popular mediante agrupación de lecturas y variación del TTL permanece prevista.

## 3. Alternativas consideradas

Caché local es simple, pero diverge entre réplicas y requiere invalidación múltiple. Memcached es una alternativa vista en clase; Redis se mantiene como propuesta del proyecto. Write-behind agrega riesgo de pérdida y no se acepta para el dato operativo. No cachear evita desfase, pero requiere comprobar la carga de lecturas.

## 4. Consecuencias y validación

Comparar la misma carga sin caché, con caché fría y caliente: p50/p95/p99, accesos a MongoDB, hit rate, errores, memoria y expulsiones. Probar cambio de tarifa, reinicio, caída y carreras de invalidación. Ninguna mejora ni cumplimiento se declara comprobado antes de obtener evidencia.

## Avance de implementación — 14 de octubre de 2026

Redis compartido implementa cache-aside con TTL de 60 s en fichas. Tras confirmar MongoDB se invalida mediante una marca de versión y operaciones Lua condicionales; un llenado anterior no puede reemplazar una versión más nueva si la invalidación fue exitosa y se conservan los datos de Redis. La política volatile-lru expulsa claves con TTL y preserva marcas sin TTL. Una prueba en Redis aislado registró 69 expulsiones, conservó V2 y rechazó el llenado V1. Las marcas consumen memoria sin expirar: retención/limpieza quedan pendientes. Un vaciado o pérdida de Redis elimina la garantía; OOM o indisponibilidad conducen a fallback con concurrencia acotada, no a un precio autoritativo cacheado. La lectura para Alquileres siempre omite Redis. Agrupación por clave y variación de TTL no se implementaron. Se ejecutó la comparación caliente frente a fallback con Redis detenido; la línea base sin dependencia de caché y la fase fría siguen pendientes. Ver [pruebas](../evidence/tests-summary.json).

## Medición real — 14 de octubre de 2026

Fuentes: [cache-warm.json](../evidence/cache-warm.json), [cache-fallback.json](../evidence/cache-fallback.json) y [cache-metrics.json](../evidence/cache-metrics.json). Revisión del backend: `8327268583782805270ff1a6156afa24a29db5c2`. Árbol documental modificado, Go 1.26.1, generador y Docker en la misma máquina.

Se consultó la misma ficha `GET /v1/vehicles/auto-001` por gateway, con carga cerrada de cinco segundos por etapa. Primero se calentó la caché; después se repitió con Redis detenido y se lo restauró. Todas las respuestas medidas fueron `200`, sin errores de transporte ni JSON inválido.

| Condición | Concurrencia | HTTP 200 | Éxitos/s | p95 (ms) |
| --- | ---: | ---: | ---: | ---: |
| Caliente | 1 | 1412 | 282,34 | 5,982 |
| Caliente | 8 | 7048 | 1403,34 | 11,736 |
| Redis detenido / fallback | 1 | 33 | 6,44 | 158,661 |
| Redis detenido / fallback | 8 | 7361 | 1470,15 | 7,883 |

| Delta de métricas, ambas réplicas | Hits | Misses | Errores Redis | Lecturas de ficha a MongoDB |
| --- | ---: | ---: | ---: | ---: |
| Caliente | 8461 | 0 | 0 | 0 |
| Fallback | 0 | 0 | 7395 | 7395 |

Los contadores se consultaron secuencialmente y se sumaron por réplica. Incluyen una comprobación previa por fase y podrían incluir tráfico simultáneo; describen lecturas de ficha instrumentadas, no todas las operaciones de MongoDB.

El resultado respalda la **reducción de accesos a la fuente** con caché caliente. No demuestra una mejora universal de latencia: a concurrencia ocho, el fallback fue más rápido en esta ejecución. El costo de detectar la falla Redis, las conexiones del driver, el conjunto pequeño de datos y los recursos compartidos no fueron aislados. Redis detenido tampoco equivale a desactivar la caché sin costo de dependencia.

La corrección de instrumentación clasifica error de transporte antes de miss. Tras un error de lectura, se consulta la fuente una sola vez y no se intenta escribir nuevamente en Redis. Las pruebas focales verificaron puerto/cliente cerrado, miss normal y conexión TCP silenciosa acotada por el contexto. La fase fría y una comparación sostenida con caché deshabilitada continúan pendientes.

El [nuevo procedimiento sostenido](../ENSAYO-CARGA-SOSTENIDA.md) fuerza un arranque frío eliminando solo la entrada de datos y conservando su generación, compara después la entrada caliente y finalmente detiene/restaura Redis para medir fallback y circuit breaker. Usa la misma ruta, concurrencia y duración, registra accesos a MongoDB y valida errores automáticamente. El procedimiento implementado no se presenta como evidencia hasta completar una ejecución real.

## Comparación equivalente de la candidata — 10/11/2026

Con el backend de `5b84ac6` se midió la misma ficha por gateway, con dos réplicas, ocho trabajadores y 20 s por fase en Docker Desktop. La [línea base](../ENSAYO-CARGA-SOSTENIDA.md#reproducir-la-línea-base-sin-caché) deja Redis activo y omite la caché en ambas réplicas. La fase fría empieza tras verificar que la ficha expiró. Se mantuvieron la fuente, el catálogo, la ruta, la concurrencia y la duración.

| Fase | HTTP 200 | p50 (ms) | p95 (ms) | p99 (ms) | Lecturas a MongoDB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Fría | 22.364 | 5,935 | 13,617 | 24,360 | 1 |
| Caliente | 23.782 | 5,865 | 12,540 | 19,789 | 0 |
| Deshabilitada | 24.272 | 5,823 | 11,496 | 20,440 | 24.273 |

Las tres fases tuvieron cero errores de transporte y JSON. Los contadores incluyen el preflight. La fase deshabilitada registró el árbol modificado por un ajuste al test React mientras corría el ensayo. Las imágenes, el código de Flota y las rutas medidas fueron los mismos. El resultado demuestra reducción de lecturas a la fuente. El p95 caliente fue mayor que el de la línea base en este equipo. [Resultados crudos](../evidence/cache-candidata-2026-11-10.json)

## Estado de los pendientes — 9 de diciembre de 2026

La fase fría y la línea base con caché deshabilitada, pendientes en las secciones del 14 de octubre, quedaron medidas en la comparación anterior y en la de la [auditoría final](../AUDITORIA-FINAL.md) del 7 de diciembre (nota inicial; [evidencia](../evidence/auditoria-final-2026-12-07/aislado-cache-fria-caliente-deshabilitada.json)). Ambas muestran el mismo resultado: la caché caliente elimina las lecturas de fichas a MongoDB, con latencia similar a la línea base. La necesidad observable que justifica la caché es la descarga de la fuente compartida, que también atiende la tarifa autoritativa de Alquileres y al indexador ([D10](ADR-010-resiliencia.md)). La latencia no es el argumento.

Desde el 9 de noviembre, Redis está envuelto por un Circuit Breaker. Cinco fallas consecutivas lo abren por 2 s; la invalidación siempre se intenta ([D10](ADR-010-resiliencia.md), [breaker.go](../../services/fleet/breaker.go)).

Siguen sin implementar la agrupación de lecturas por clave, la variación del TTL y la limpieza de las marcas de versión, que no tienen vencimiento ([cache.go](../../services/fleet/cache.go)).

## 5. Referencias e historial

Material en `clases.zip`: `teoria/03-cache.md`, `practica/clase-3-cache.md` y `teoria/06-gateway-lb-discovery.md`. [D3](ADR-015-persistencia-v2.md), [D10](ADR-010-resiliencia.md).

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.2 | 10 de octubre de 2026 | Primera propuesta de caché compartida, frescura y medición |
| 0.3 | 14 de octubre de 2026 | Implementación propia, evidencia local y pendientes registrados |
| 0.4 | 10 de noviembre de 2026 | Comparación equivalente fría, caliente y deshabilitada de la candidata |
| 0.5 | 9 de diciembre de 2026 | Registro de la comparación de la auditoría final (07/12), Circuit Breaker de caché, estado de los pendientes y reubicación de la sección del 10/11 después de los metadatos |
