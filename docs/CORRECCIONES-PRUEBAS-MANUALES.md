# Correcciones de pruebas manuales

Fecha: 7 de diciembre de 2026. Rama feature/auth-security-improvements.

## Diagnóstico y solución

| Punto | Causa comprobada | Corrección y verificación |
| --- | --- | --- |
| Rentals route=unmatched | Las rutas personales asignaban Pattern después de clonar la solicitud. El middleware exterior lee la solicitud original. GET de mantenimiento también asignaba el patrón sobre una copia contextual | Asignar el patrón antes de clonar. Tests de POST y GET exitosos y logs reales confirman las rutas normalizadas, Correlation ID y Trace ID conservados |
| PostgreSQL caído aparenta cierre de sesión | La carga inicial de /v1/auth/me convertía cualquier error en usuario nulo. Los errores de almacenamiento se propagaban correctamente, pero la presentación de cuentas respondía 500 genérico | Solo 401 invalida la sesión. Un fallo temporal muestra indisponibilidad y reintento, conservando el estado desconocido. Cuentas responde 503 SERVICE_UNAVAILABLE sin eliminar cookies. PostgreSQL detenido realmente: cookies intactas y recuperación sin otro login |
| Retiro anticipado genérico | Período de retiro y transiciones inválidas compartían INVALID_STATE, cuyo mensaje fijo ocultaba la diferencia | PICKUP_OUTSIDE_PERIOD, HTTP 409, informa que el retiro debe ocurrir desde startsOn inclusive y antes de endsOn. El estado permanece RESERVED. Tests de ambos límites y recorrido web anticipado aprobados |
| Alta con Indexer caído | Guardado autoritativo y outbox no esperan a la búsqueda. La confirmación no explicaba la consistencia eventual | Mantener 201 y ficha legible, con aviso de demora en el buscador en ambos accesos de alta. Indexer detenido: alta por formulario, ficha GET 200 y búsqueda pendiente. Tras restaurarlo, el vehículo aparece |
| Año de fabricación | Frontend usaba la zona del navegador y backend la del proceso. Los históricos sin patente podían evitar la validación de un año informado | Usar America/Buenos_Aires en ambos lados. Validar entero entre 1900 y año actual más uno, también si un histórico informa año sin patente. Conservar el año desconocido de históricos. Tests de límites, calendario y rechazo por API directa aprobados |

Se conserva la política de años existente en seguridad y contratos: hasta el año actual más uno, admitiendo el modelo del año siguiente. No se introdujo un rango nuevo. Las altas siguen requiriendo patente y año; el año desconocido solo se conserva en perfiles históricos sin patente.

## Pruebas

- go test ./... y go vet ./... aprobados. Clientes y Alquileres usaron PostgreSQL real; Flota usó MongoDB real. Los esquemas y bases de prueba pertenecen al laboratorio aislado. Otros casos optativos mantienen sus condiciones de ejecución.
- Build TypeScript/Vite aprobado. Vitest: 81 casos aprobados y 2 pruebas optativas omitidas, sin presentarlas como ejecutadas.
- check-api-docs.py: 53 operaciones y 288 ejemplos válidos. Contratos actualizados para 503 de cuentas, PICKUP_OUTSIDE_PERIOD y año de fabricación.
- Cinco escenarios de navegador Chrome y Docker reales aprobados. Los logs de Rentals preservan los identificadores enviados y el contexto de traceparent.
- Revisadas visualmente las capturas de indisponibilidad de sesión y restricción de retiro, disponibles localmente en output/.
- Una primera ejecución de integración MongoDB falló por una extracción incorrecta de la contraseña del entorno de prueba. Se corrigió el comando de verificación y se repitió la suite satisfactoriamente, sin modificar la aplicación por ese fallo.
- La automatización de navegador requirió ajustar un selector que encontraba dos apariciones del código de reserva. Los cinco escenarios definitivos aprobaron.

La [evidencia JSON](evidence/regresiones-manuales-2026-12-07.json) conserva resultados, rutas e identificadores de trazas. Se usó GODEBUG=goindex=0 como ajuste local del índice Go en Windows.

## CI del commit 9234a32

- [Backend](https://github.com/Gerpeirone/Car-Cruds/actions/runs/47749627490): contratos, pruebas/análisis estático y Docker Compose/recorrido persistente aprobados.
- [Frontend](https://github.com/Gerpeirone/Car-Cruds/actions/runs/47749627675): aprobado.

Estos resultados corresponden a 9234a32. La CI del nuevo commit se consulta separadamente tras publicarlo.

## Reproducción y preservación

Se reutilizó cc-startup-audit-20261207 con su fuente de laboratorio en tmp/startup-clean-20261207. Se reconstruyeron Clientes, Alquileres, Flota y web. Las caídas de PostgreSQL e Indexer ocurrieron únicamente en ese proyecto.

scripts/ui-review/regressions.mjs solo acepta proyectos con prefijo cc-startup-audit-, verifica la etiqueta del contenedor web y obtiene su puerto desde Docker. Requiere BROWSER, REGRESSION_PROJECT y REGRESSION_ADMIN_TOKEN cargados privadamente desde el laboratorio. Crea cuentas ficticias por la interfaz y prepara un administrador mediante la API administrativa existente. Cancela su reserva y desactiva su vehículo, conservando historia. No contiene credenciales reales versionadas.

```powershell
node scripts/ui-review/regressions.mjs
```

Hospital y Gimnasio conservan sus servicios, contratos, adaptadores y pantallas. Sus pendientes anteriores de conexión real no cambian.

cc-own-rentals conserva los mismos contenedores y fechas de inicio. No se reconstruyó esa instancia; sus datos y volúmenes se preservaron. El laboratorio se detuvo después de verificar, sin eliminar contenedores ni volúmenes. Para probar las correcciones en otra instancia se deben construir sus imágenes con esta revisión.

No se realizó merge a main.
