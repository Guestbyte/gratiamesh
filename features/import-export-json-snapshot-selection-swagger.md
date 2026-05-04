# SofIA Light Feature: Import/Export JSON Snapshot con selección dinámica (Swagger)

## Resumen
Añadir a `gratiamesh` una funcionalidad de **importación/exportación en JSON** para capturar/restaurar el **contenido** actual de la base de datos (SQLite) como un *snapshot lógico*, permitiendo al usuario:

1. **Exportar**: seleccionar qué elementos incluir en el fichero JSON.
2. **Importar**: seleccionar qué elementos del fichero JSON importar.
3. Ejecutar el import en modo **Append sin borrar**, con manejo de conflictos para entidades con constraints (p.ej. `subscriptions.name` y `llms.name`).

Además, la lista de “recursos” exportables/importables debe descubrirse **dinámicamente** a partir del `openapi.json` (Swagger/OpenAPI) del backend, de forma similar a `api-explorer`.

## Implementación realizada (estado actual)
- UI: se añadió un menú `Settings` y una página `/settings` con el flujo de Import/Export JSON.
- UI: la importación/exportación muestra confirmación mediante un modal con resumen de resultados.
- UI: el descubrimiento de recursos exportables/importables se hace leyendo `/openapi.json` y emparejando `GET list` + `POST create`.
- UI: la importación opera en modo **Append sin borrar** llamando directamente a los `POST` CRUD por recurso.
- Backend: se ajustó `POST /api/v1/llm` para que, ante duplicados `UNIQUE (llms.name)`, devuelva `409` para que la UI pueda marcar como `skipped`.

## Objetivos
1. Proveer un **snapshot lógico** (contenido) y estable en el tiempo.
2. Implementar UI de **selección granular** por tipo de entidad y por elemento.
3. Implementar el import/export en la **UI** llamando directamente a los endpoints CRUD descritos en OpenAPI.
4. Hacer que el sistema sea **extensible**: si en el futuro se añade una entidad CRUD nueva que exponga `GET` (list) y `POST` (create) con `application/json`, la feature la detectará automáticamente.

## No objetivos (por ahora)
1. No implementar “replace” (borrar lo existente).
2. No implementar sincronización por “diferencias” (diff) entre snapshots.
3. No implementar versionado completo del esquema JSON más allá de un `schema_version` básico.

## Alcance en SofIA Light (hoy)
Entidades actuales:
1. `subscriptions` (`name` es `unique`).
2. `llms` (`name` es `unique`).

## JSON Snapshot: semántica
### Qué incluir
- Incluir únicamente **campos lógicos necesarios** para crear los recursos.
- El snapshot debe incluir los campos de “create”, y por tanto soportar `extra` y credenciales como `llms.api_key`.

### Qué excluir
- Excluir cualquier campo derivado o técnico para que el snapshot sea portable, por ejemplo:
  - `id`
  - `created_at`, `updated_at`
  - `subscriptions.last_execution`

> Resultado: el JSON exportado es “contenido” y permite regenerar el estado a partir de él.

### Estructura del JSON (propuesta)
```json
{
  "schema_version": 1,
  "generated_at": "2026-01-01T00:00:00Z",
  "resources": {
    "subscriptions": {
      "endpoint_key": "subscriptions",
      "values": [
        {
          "name": "sub-1",
          "url": "https://example.com/webhook",
          "cron": "0 * * * *",
          "user_ids": ["user1"],
          "roles": ["admin"]
        }
      ]
    },
    "llms": {
      "endpoint_key": "llm",
      "values": [
        {
          "name": "gpt-4o",
          "provider": "openai",
          "model_name": "gpt-4o",
          "base_url": null,
          "api_key": "....",
          "enabled": true,
          "max_input_tokens": null,
          "max_output_tokens": null,
          "temperature": null,
          "extra": {}
        }
      ]
    }
  }
}
```

Notas:
- `resources.{resource}.values[]` siempre contiene el payload compatible con el `POST` de creación asociado.
- `generated_at` es informativo; el `import` no debe depender de él.

## Selección dinámica basada en OpenAPI/Swagger
La UI debe detectar qué recursos soporta el backend **sin hardcodear** las entidades.

### Regla de detección (contracto OpenAPI)
Un “recurso” es exportable/importable si existe:
1. Un endpoint `GET` para listar el recurso (collection/list).
2. Un endpoint `POST` para crear el recurso (create) con `Content-Type: application/json`.

Implementación recomendada en UI:
1. Cargar `/openapi.json`.
2. Buscar operaciones donde:
   - `method = GET` y el path corresponda a lista (devuelve array en el response schema).
   - existe un `POST` “emparejado” para el mismo “recurso” (mismo path base o patrón equivalente).
3. Derivar `endpoint_key` a partir del path (ej. `/api/v1/subscriptions` -> `subscriptions`, `/api/v1/llm` -> `llm`).

### Selección por elemento
Para cada recurso detectado:
1. Llamar al `GET` de colección.
2. Mostrar una tabla/listado con checkboxes.
3. Para cada elemento:
   - derivar una etiqueta humana (preferir `name`, si no existe, usar un resumen del JSON).

## Export: flujo de UX
1. Usuario entra a “Import/Export”.
2. Se detectan recursos desde Swagger.
3. Se carga la DB por recurso (listas via endpoints `GET`).
4. Usuario marca qué elementos exportar (por recursos y por elementos).
5. UI genera el JSON:
   - toma el objeto completo del GET
   - filtra a los campos compatibles con el `POST` de create (request-body schema)
   - elimina campos técnicos (`id`, timestamps, etc.)
6. Descarga del fichero `.json`.

## Import: flujo de UX
1. Usuario sube un `.json` (snapshot).
2. UI valida:
   - que exista `resources`
   - que cada `resource` tenga un `values[]`
3. UI presenta checkboxes por recurso y por elemento del fichero.
4. Usuario confirma import.
5. UI llama al backend en modo **append sin borrar**:
   - `POST` al endpoint detectado (por recurso)
   - body = payload del elemento seleccionado (filtrado a request-body create)
6. Backend responde con un resumen por recurso:
   - `imported` (cuántos se insertaron)
   - `skipped` (por conflictos esperables, p.ej. `409`)
   - `errors` (fallos no recuperables)

## Manejo de conflictos
### Semántica deseada
- Entidades con constraints `UNIQUE`:
  - al importar un elemento que ya existe, **no debe abortar todo el import**.
  - debe continuar e informar como `skipped`.

### Contracto HTTP esperado
- Para conflictos (p.ej. `IntegrityError`) el backend debe devolver:
  - `409 Conflict` con `detail` razonable.

### Caso SofIA Light actual (nota)
- `subscriptions` ya captura `IntegrityError` y devuelve `409`.
- `llm` debe alinearse para que el import pueda detectar “skipped” de forma fiable también.

## Backend: cambios realizados (mínimo)
Se implementó la alternativa de menor acoplamiento:
- La UI llama directamente a los `POST` CRUD por elemento seleccionado, usando los endpoints detectados en `openapi.json`.
- El backend **no** implementa un endpoint adicional de snapshots (`/api/v1/snapshots/import`).

Para que el import pueda continuar con “skipped” ante conflictos `UNIQUE`:
1. Se ajustó `POST /api/v1/llm` para que capture `IntegrityError` y devuelva `409 Conflict` (igual que ya ocurría con `subscriptions`).
2. Se añadieron tests para asegurar que un duplicado de `llms.name` devuelve `409`.

## Seguridad
1. El snapshot incluye `llms.api_key`. Esto implica:
   - advertencia al usuario en UI (“El fichero contiene secretos”).
   - evitar logging del contenido en backend.
2. Recomendación: permitir configuración de “redacción” opcional en export (p.ej. `api_key` enmascarado), pero **por ahora** el requisito es “incluir todo”.

## Tests
1. Unit tests backend (pytest):
   - `POST /api/v1/llm` con nombre duplicado -> `409` (para que la UI pueda marcar como `skipped`).
   - (ya existente) `POST /api/v1/subscriptions` con nombre duplicado -> `409`.
2. Tests del parsing/filtrado y generación en frontend (Vitest):
   - confirmar que el JSON exportado contiene solo campos compatibles con el `POST` create del endpoint.
3. Tests de smoke:
   - round-trip: export -> import -> export sin pérdida (a nivel lógico).

## Métricas de aceptación (criterios de “Done”)
1. UI permite seleccionar recursos y elementos para export/import.
2. El export/import funciona con los recursos que aparecen en `openapi.json`.
3. Import funciona en modo append sin borrar y no aborta ante conflictos; los duplicados se marcan como `skipped`.
4. Si se añade una nueva entidad CRUD en el backend siguiendo el patrón OpenAPI (GET list + POST create), la UI la detecta automáticamente.

