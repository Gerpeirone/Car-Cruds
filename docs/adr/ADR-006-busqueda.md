# ADR-006 — Búsqueda de vehículos e índice derivado

> **Auditoría final — 07/12/2026:** con 16 vehículos modificados en paralelo y 32 lectores concurrentes, las 96 transiciones de dos corridas (alta, modificación y baja) fueron visibles en la búsqueda en menos de 5 s, con un máximo de 1,32 s y lecturas de fondo sin errores; ver [auditoría final](../AUDITORIA-FINAL.md).

| Campo | Valor |
| --- | --- |
| Decisión del enunciado | D6: búsqueda |
| Versión documental | 0.5 |
| Fecha | 9 de diciembre de 2026 (registro de la medición bajo carga del 7 de diciembre) |
| Estado | Índice operativo; frescura medida en CI y bajo carga en laboratorio (máximo 1,32 s); reconstrucción con índice sombra pendiente |
| Hito | Entrega 2 — 23 de octubre de 2026 |

## 1. Contexto

El catálogo requiere paginación, filtros por características y orden por tarifa. Un motor separado permite un modelo de lectura especializado; agrega infraestructura y desfase. El volumen y beneficio de rendimiento todavía no están medidos. La consigna requiere un motor de búsqueda y la clase 5 ofrece Solr como referencia.

## 2. Decisión

Se propone Solr con un documento derivado por vehículo: identificador estable, características necesarias para búsqueda, tarifa de referencia y versión. Los campos y tipos concretos se definirán con los casos de consulta; el índice no contiene perfiles de personas ni evidencia clínica.

Flota ofrece una abstracción de búsqueda y traduce filtros/orden hacia Solr en un adaptador. Proporciona paginación, filtros de marca, categoría, transmisión y plazas, y al menos orden por tarifa con un criterio estable de desempate. La disponibilidad por período permanece en Alquileres; un resultado de búsqueda no confirma precio ni reserva.

Las modificaciones de Flota generan `VehicleChanged.v1` mediante outbox. El indexador interno aplica upsert con identificador estable y comparación atómica de versión: duplicados o versiones anteriores no revierten la proyección. Se incluyen modificaciones y bajas, con tratamiento de eliminación por definir. El índice se actualiza aunque no haya búsquedas de usuarios.

Se conserva un objetivo de retraso máximo de 5 segundos en operación normal, desde el cambio durable en Flota hasta su visibilidad en consulta. Ante atrasos se observará backlog y antigüedad; se conserva la fuente para reconstrucción. La primera medición reproducible de este objetivo se registra abajo; no sustituye una distribución bajo carga.

### Medición reproducible de frescura

El recorrido `go run ./cmd/smoke` mide por separado alta, actualización de versión/tarifa y baja lógica de un vehículo exclusivo. Para cada escritura inicia un reloj monotónico **antes** de enviar el POST/PUT al gateway, confirma la versión devuelta y consulta `/v1/vehicles/search` cada 200 ms hasta observar la versión esperada o su ausencia tras la baja. Exige que cada transición sea visible antes de 5 s desde el inicio de su escritura. Este intervalo incluye red, procesamiento y commit, por lo que es una **cota superior conservadora** del retraso real desde el commit; no se atribuye a MongoDB una marca de commit que la API no expone. Registrar revisión, entorno y los tres tiempos; cualquier exceso o error de búsqueda falla el recorrido. La medición de un vehículo en operación normal no demuestra un máximo universal bajo carga, caída del broker o reconstrucción.

La reconstrucción prevé un índice nuevo, carga desde Flota, incorporación de cambios durante la carga, validación y cambio controlado. No debe eliminarse trabajo confirmado ni depender de datos del broker como única fuente.

## 3. Alternativas consideradas

Consultas directas a MongoDB reducen piezas, pero no satisfacen la elección de motor requerida. Elasticsearch/OpenSearch son alternativas; Solr se propone por la práctica de cátedra. Buscar únicamente después de sincronizar bajo demanda introduce retraso indefinido. Copiar todo el modelo operativo expone datos que la consulta no necesita.

## 4. Consecuencias y validación

Se acepta consistencia eventual del descubrimiento. Si Solr cae, se informa búsqueda no disponible; ficha por identificador y confirmación pueden continuar con sus fuentes. No se presenta un error como lista vacía exitosa.

Validar filtros, paginación y orden; duplicados, desorden, bajas y reconstrucción; medir latencia y retraso extremo a extremo bajo carga y recuperación. La evidencia disponible y los pendientes se distinguen en la sección de avance.

## Avance de implementación — 14 de octubre de 2026

Solr implementa filtros, orden y paginación; VehicleChanged se publica ante cambios. El indexador lee la versión vigente de MongoDB y aplica actualización condicional de Solr para impedir retroceso. Las bajas son lógicas y dejan de aparecer como activas. El recorrido observó una actualización en 1265 ms desde el primer sondeo; no mide el objetivo de 5 s desde commit. La reconstrucción inicial vuelve a encolar la fuente hacia el mismo core: la solicitud responde 202 pendiente y una comparación posterior verificó dos documentos activos y versiones iguales. La propuesta de índice nuevo con intercambio controlado sigue sin implementar. Ver [persistencia/reindexación](../evidence/runtime-persistence.json).

## Medición de operación normal — 9 de noviembre de 2026

El [trabajo Compose de CI](https://github.com/Gerpeirone/Car-Cruds/actions/runs/42745574484/job/129597135342), revisión `2dc9c61`, terminó correctamente. El paso «Verificar API y publicación de historial» ejecutó el recorrido `cmd/smoke` con PostgreSQL, MongoDB, RabbitMQ, Solr, gateway y Flota reales. El nuevo control falla si alta, actualización o baja superan individualmente 5 s desde antes de su escritura HTTP; las tres pasaron, por lo que cada cota observada fue **menor que 5 s**. Los milisegundos exactos están en los logs del trabajo; no se copiaron a este documento porque la API pública de logs respondió 403 sin autenticación. Este resultado no prueba un máximo bajo carga sostenida, recuperación del broker ni reconstrucción del índice.

El [ensayo de carga sostenida](../ENSAYO-CARGA-SOSTENIDA.md) mantiene tráfico de búsqueda durante treinta segundos y exige que el recorrido completo de alta, actualización y baja termine mientras esa carga sigue activa. La CI ejecutará esta comprobación con dependencias reales; sus resultados se registrarán después de la primera ejecución satisfactoria, sin anticipar cumplimiento.

## Medición bajo carga — 7 de diciembre de 2026

El procedimiento sostenido anterior sigue sin una ejecución completa registrada ([ENSAYO-CARGA-SOSTENIDA](../ENSAYO-CARGA-SOSTENIDA.md)). La [auditoría final](../AUDITORIA-FINAL.md) midió la frescura bajo carga con otro procedimiento, en el entorno aislado: dos corridas, 16 vehículos modificados en paralelo y 32 lectores concurrentes. Las 96 transiciones (alta, modificación y baja) fueron visibles antes de 5 s, medidas desde antes de cada escritura HTTP. Valores p50: alta 1244–1269 ms, modificación 1239–1256 ms y baja 1160–1241 ms. Máximo: 1324,7 ms. Las 8997 lecturas de fondo no tuvieron errores ([corrida 1](../evidence/auditoria-final-2026-12-07/aislado-frescura-carga-1.json), [corrida 2](../evidence/auditoria-final-2026-12-07/aislado-frescura-carga-2.json)). El resultado cumple el objetivo de 5 s en laboratorio. No mide la recuperación del broker ni una reconstrucción, y no hay una métrica continua de retraso con alerta ([D11](ADR-011-observabilidad.md)).

## 5. Referencias e historial

Material en `clases.zip`: `teoria/05-motores-de-busqueda.md` y `practica/clase-5-solr.md`. [D3](ADR-015-persistencia-v2.md), [D5](ADR-016-comunicacion-v2.md).

| Versión | Fecha | Cambio |
| --- | --- | --- |
| 0.2 | 10 de octubre de 2026 | Primera propuesta de búsqueda y actualización del índice |
| 0.3 | 14 de octubre de 2026 | Implementación propia, evidencia local y pendientes registrados |
| 0.4 | 9 de noviembre de 2026 | Método y primera medición de frescura desde la escritura en CI |
| 0.5 | 9 de diciembre de 2026 | Registro de la medición bajo carga del 7 de diciembre (máximo 1,32 s) y distinción respecto del ensayo sostenido sin ejecutar |
