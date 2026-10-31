# Plan: proveedor en directo (OpenRouter) y Bifrost opcional

Estado: implementado en `cursor/direct-llm-upstream-5786` y revisado.

Ajustes de la revisión: el wizard directo consulta `GET /v1/models` del proveedor (no asume visión ni contexto); un `upstream` desconocido responde 400; el cliente directo no comparte el circuit breaker de Bifrost; reconcile no empuja filas `direct`.

Cada proveedor de `gratia.llm_providers` elige su ruta. Los modelos heredan esa ruta. No hay variable `GRATIA_LLM_UPSTREAM`. En la misma instancia pueden convivir un proveedor `direct` y otro `bifrost`.

Complejidad: **M** / ~800–1200 LOC / riesgo medio (streaming de tool calls) / `llmgateway`, handlers de LLM y setup, UI de providers, wizard `/admin/setup` / verificación: prueba de chat con tools por el camino directo y el wizard con Bifrost apagado.

Postgres, la cola de jobs y pgvector no cambian. SQLite y Lance quedan fuera.

## 1. Comportamiento

| Ruta | Qué hace una llamada de chat, embedding, OCR o probe |
|------|--------------------------------------------------------|
| `bifrost` | Igual que hoy. El id que sale es `BifrostModelID(provider, model_name)` hacia `BIFROST_BASE_URL`. |
| `direct` | El transporte registrado para `kind` llama al API del proveedor con la key de `llm_providers`. |

La key sigue en `api_key_enc` (`ResolveLLMAPIKey`). No se duplica en la fila del modelo.

### Registro de transportes directos

Un mapa `kind → DirectTransport`. Esta entrega registra solo `openrouter`.

| `kind` | Directo en esta entrega | Base URL | Forma del body |
|--------|-------------------------|----------|----------------|
| `openrouter` | Sí | `https://openrouter.ai/api/v1` | Chat completions y embeddings de OpenAI. `model` = `model_name` tal cual (`openai/gpt-4o`). No se vuelve a prefijar `openrouter/`. |
| `openai` | No. Mismo cliente OpenAI con otra base URL y otro header; hueco en el registro. | `https://api.openai.com/v1` | Igual que OpenRouter. |
| `anthropic` | No. La API Messages no es la de OpenAI. Hueco distinto. | `https://api.anthropic.com` | Trabajo aparte. |
| `azure`, `bedrock`, `ollama`, `gemini`, `groq`, `mistral`, `cohere`, `custom`, … | No | — | Siguen en Bifrost. |

La UI deja elegir OpenAI y Anthropic en ruta `direct` y los muestra deshabilitados («directo aún no disponible»). El API rechaza esa combinación con 400 y el mismo texto. No se guarda a medias.

Mezclar el mismo catálogo por las dos rutas exige dos filas de proveedor, por ejemplo `openrouter` (`direct`) y `openrouter-bifrost` (`bifrost`). Dos modelos que comparten proveedor comparten ruta.

## 2. Esquema

Migración Goose siguiente a `00113`:

```sql
ALTER TABLE gratia.llm_providers
  ADD COLUMN upstream text NOT NULL DEFAULT 'bifrost';

ALTER TABLE gratia.llm_providers
  ADD CONSTRAINT llm_providers_upstream_check
  CHECK (upstream IN ('direct', 'bifrost'));
```

Las filas actuales quedan en `bifrost`. El despliegue que ya usa Bifrost no cambia hasta que un admin edite el proveedor.

`queries/llm_providers.sql`: incluir `upstream` en insert, update y list. `make sqlc-generate`. No editar `internal/db/` a mano.

`kind` no se amplía. La lista de `00067_llm_provider_api_key.sql` se mantiene.

## 3. Resolución en runtime

Punto único, usado por chat de agentes, `/v1/chat/completions`, `/v1/responses`, embeddings de knowledge, OCR, eval y el probe de setup:

1. Cargar `gratia.llms`.
2. Cargar `gratia.llm_providers` por `provider` (el name canónico, `BifrostProviderName`).
3. Leer `upstream`.
4. `bifrost` → cliente actual. El campo `model` del JSON es `BifrostModelID`.
5. `direct` → `DirectTransport` del `kind`. El campo `model` es `EffectiveModelName` sin el prefijo del proveedor Gratia.

`prepareChatBifrost` (`handlers/chat_upstream.go`) y `BifrostModelFromLLM` (`embedding/resolve.go`) dejan de asumir Bifrost. Pasan a devolver el id y el cliente según `upstream`. El storage key de `chunk_embeddings.embedding_model` no cambia de formato: sigue identificando el modelo, no la ruta. Reindexar no es obligatorio al pasar un proveedor de `bifrost` a `direct` si el id de embedding que guarda OpenRouter coincide con el que ya está en las filas. Si no coincide, el retrieve no mezcla vectores de otro modelo; hace falta reindex. El probe de conexión debe decirlo.

Streaming: `BifrostChatModel.Stream` ya parsea SSE OpenAI (`data:`, `[DONE]`, tool calls por trozos). El transporte directo reutiliza ese parser. El sobre `{"_idx","args"}` que añadió Bifrost y rompió `extractArgsPayload` no aplica en directo. Hay que cubrirlo con un test de fragmentos de tool call al estilo OpenAI, no solo con el test del sobre de Bifrost.

Auth del transporte OpenRouter: `Authorization: Bearer <key>`. Opcional y vacío por defecto: `HTTP-Referer` y `X-Title` desde `config` jsonb del proveedor, no desde env.

Errores: 401/402/429 del upstream se devuelven como error de proveedor, no como «Bifrost unreachable».

## 4. Panel de providers

Build → Models → Providers (`gratia-frontend/src/pages/admin/build/models.astro`, `public/lib/admin/models/models-providers.js`).

En el formulario de credencial compartida:

- Selector **Ruta**: `direct` (etiqueta «Directo») o `bifrost` (etiqueta «Bifrost»).
- Si `direct` y el kind no está en el registro, el selector de kind deshabilita ese kind o el guardado muestra el 400.
- Hint actual («Bifrost id models route on») pasa a depender de la ruta. En `direct`, el hint dice que el id de modelo es el del catálogo del proveedor.

API ya existente de providers (`handlers/llm_provider.go`, tools `gm_*` de platform): aceptar y devolver `upstream`. Ausente en el JSON = `bifrost`, para no romper clientes viejos.

Create y update validan la pareja `(kind, upstream)` en el servidor. La UI no es la única barrera.

No se añade un ajuste global en Settings. La ruta vive en el proveedor.

## 5. Wizard de primer arranque (`/admin/setup`)

El paso de contraseña no cambia.

### Salud

Hoy `GET /health` marca `status: degraded` si Bifrost no responde, y el wizard (`setup.astro`, fase `health`) espera Postgres, Bifrost y object storage.

Nuevo contrato de `/health`:

| Situación | `bifrost` | `status` |
|-----------|-----------|----------|
| Algún proveedor con `upstream=bifrost`, y Bifrost responde | `ok` | no lo baja |
| Algún proveedor `bifrost`, y Bifrost no responde | `error` | `degraded` |
| Ningún proveedor `bifrost` (instancia vacía o solo `direct`) | `skipped` | no lo baja |

En el primer arranque todavía no hay filas. La fase `health` no bloquea por Bifrost. Sigue bloqueando por Postgres y por object storage. Cuando el operador elige ruta Bifrost en el paso del modelo, el probe exige Bifrost sano y la UI lo dice. Si elige `direct`, el probe no llama a Bifrost.

`/api/v1/ready` no debe empezar a exigir Bifrost si hoy no lo hace. `/health` es el que usa el wizard.

### Formulario del modelo

Campos actuales: kind, provider id, API key, model name. Se añade **Ruta**, default `direct`.

- Kinds ofrecidos en `direct`: solo `openrouter`.
- OpenAI y Anthropic se listan deshabilitados en esa ruta.
- El resto de kinds solo aparecen si la ruta es `bifrost`.
- Provider id y API key igual que ahora.
- Model name: id del catálogo OpenRouter (`openai/gpt-4o`), placeholder actual.

El probe de `PostSetupBaseModel` se mantiene: visión, tool calling, contexto ≥ 16384, respuesta en 20 s, no embeddings. Solo cambia el cliente: transporte directo si la ruta es `direct`. El alta sigue guardando el proveedor, crea el LLM y lo asigna a `gratia-assistant`.

La entrevista del asistente (`setupwizard.FirstRunAddendum`) no cambia. No menciona Bifrost.

## 6. Health, reconcile y Compose

- `handlers/health.go` y `footer.go`: sonda Bifrost solo si existe al menos un proveedor `bifrost`. Si no, `skipped`.
- `jobs/worker_reconcile.go`: no sincroniza proveedores `direct` con Bifrost. Los `bifrost` siguen igual.
- Compose y Helm no pierden el servicio Bifrost. Sigue siendo el camino de los proveedores que lo pidan. Apagarlo es una decisión de despliegue cuando ningún proveedor lo usa. Este plan no cambia `docker-compose.yml`.

## 7. Pruebas

- Unit: pareja `(kind, upstream)` rechazada; id de modelo directo no lleva prefijo `openrouter/` duplicado; id Bifrost sigue siendo `provider/model`.
- Unit: parser SSE con tool-call deltas de OpenAI (argumentos partidos, sin sobre Bifrost) produce un objeto JSON.
- Handler: crear proveedor `direct` + `openrouter` no llama a Bifrost. Crear `direct` + `azure` → 400.
- Wizard: `POST /api/v1/setup/base-model` con transporte falso; `/health` sin Bifrost y sin proveedores `bifrost` no queda `degraded`.
- Manual en el VPS, después de implementar: un turno con tool (`gm_list_llms` o equivalente) por el proveedor directo, y un modelo que siga en Bifrost en la misma instancia.

## 8. Fuera de alcance

- Implementar el transporte `openai` o `anthropic`.
- Quitar el contenedor Bifrost del Compose de producción.
- Borrar `BifrostClient`.
- Ruta distinta por modelo dentro del mismo proveedor.
- SQLite, Lance, o dejar de usar Postgres.
- Migrar vectores ya indexados. Si el id de embedding cambia, el operador reindexa.

## 9. Orden de implementación

1. Migración + sqlc + validación `(kind, upstream)`.
2. Transporte OpenRouter y el punto único de resolución. Tests de id y de SSE.
3. Cablear chat, embeddings, OCR, eval y probe al punto único.
4. API y UI de providers.
5. `/health` y el wizard.
6. Reconcile ignora `direct`.
