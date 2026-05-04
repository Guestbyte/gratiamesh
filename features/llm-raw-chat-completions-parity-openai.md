# SofIA Light — Paridad LLM: `/raw` + Chat Completions (OpenAI como proveedor único, MVP)

## Resumen

Traer a **gratiamesh** un camino de inferencia compatible con el **proxy de SofIA**: poder llamar a un endpoint estilo **`/raw/v1/chat/completions`** con un cuerpo tipo **OpenAI Chat Completions**, resolviendo el modelo contra la configuración persistida en SQLite (`llms`) y devolviendo una respuesta en formato **OpenAI** (no streaming primero; streaming en fase siguiente).

Este documento fija **alcance**, **campos mínimos**, **separación de responsabilidades**, **rol de LangGraph** y **opciones de librerías/versiones** para implementación incremental.

## Objetivos

1. **Paridad de uso** con clientes que ya hablan con SofIA vía `POST {base}/raw/v1/chat/completions` (mismo contrato HTTP de alto nivel).
2. **Un solo proveedor en MVP**: **OpenAI** (API oficial o compatible si `base_url` apunta a un proxy compatible).
3. **Reutilizar** el CRUD de LLMs existente (`GET/POST /api/v1/llm`, tabla `llms`: `name`, `provider`, `model_name`, `base_url`, `api_key`, `enabled`, límites, `temperature`, `extra`).
4. **Separar** claramente: routing HTTP → resolución de modelo → cliente de proveedor → normalización de respuesta.

## No objetivos (MVP)

- Paridad completa con **Keycloak**, roles por modelo y JWT del proxy (se propone auth simplificada; ver más abajo).
- **Embeddings**, **audio**, **moderations**, **responses** API (pueden documentarse como fases posteriores alineadas con `proxy/docs/endpoints/`).
- **Agentes multi-paso**, grafos, memoria persistente de hilo — **no requieren LangGraph** para el MVP de “un modelo → una respuesta chat”.
- Soporte **multi-proveedor** (Azure, Vertex, Ollama…) en el mismo código de producción: se deja preparado vía capa de adaptador, pero MVP valida solo `provider == "openai"` (o convención documentada).

## Referencia: SofIA Proxy

En el monorepo, el proxy expone rutas bajo el prefijo desplegado (`root_path`), p. ej.:

- `GET /raw` — metadatos de la API (en dev típico `http://host:8888/raw`).
- `POST /raw/v1/chat/completions` — chat completions (documentado en `proxy/docs/endpoints/chat-completions.md`).

Implementación relevante:

- `proxy/src/main.py`: monta `/v1/chat/completions` y duplica sin prefijo; LiteLLM + estrategias de completado.
- `proxy/src/services/model_access.py`: resuelve modelo por ID, comprueba `enabled` y roles vs Keycloak.
- `proxy/src/endpoints/chat_completions.py`: cuerpo tipo OpenAI, streaming SSE, herramientas, etc.

**Contrato esperado por clientes (resumen):**

| Elemento | Valor |
|----------|--------|
| Método | `POST` |
| Ruta | `{base}/v1/chat/completions` con `base` = prefijo tipo `/raw` en despliegue |
| Headers | `Authorization: Bearer <API_KEY>` (proxy); Content-Type `application/json` |
| Body mínimo | `model` (string), `messages` (array de `{role, content}`) |
| Opciones frecuentes | `stream`, `temperature`, `max_tokens`, `tools`, `tool_choice` |

Respuesta no streaming: forma **OpenAI** (`id`, `object`, `choices[].message`, `usage`, …).

## Estado actual en gratiamesh

- **Modelo `LLM`** y **CRUD** bajo `/api/v1/llm` — listo para almacenar credenciales y `model_name` de OpenAI.
- **Implementado (F1):**
  - `GET /raw` — metadatos (público).
  - `GET /raw/health` — health (público).
  - `GET /raw/v1/models` y `GET /raw/models` — listado estilo OpenAI/proxy SofIA: `{"data":[{"id":"<llms.name>","object":"model","created":null,"owned_by":"gratiamesh","provider":"gratiamesh-raw"},…]}`; solo LLMs con `enabled=true`; misma auth que chat completions.
  - `GET /api/v1/models` — **mismo JSON** que `GET /raw/v1/models`, con auth de sesión admin (`/api/v1`), para el API Explorer y clientes que solo usan la base `/api/v1`.
  - `POST /raw/v1/chat/completions` — resuelve `model` contra `llms.name` **o** `llms.model_name`, solo `provider=openai`; soporta `stream=true` (SSE) y `stream=false` (JSON). **Tools:** se reenvían `tools`, `tool_choice`, `parallel_tool_calls` y mensajes con `tool_calls` / `tool_call_id` al proveedor (paridad con proxy SofIA / clientes como RooCode). Sin esto, el modelo puede “inventar” XML de herramientas en el texto.
  - Llamada al proveedor: **SDK `openai` async** + grafo **LangGraph** de un solo nodo (`backend/services/langgraph_chat.py`).
  - **Auth:** `Authorization: Bearer <api_key>` (cada usuario tiene una api_key única en Users; se genera al crear y se puede regenerar en Settings); si no hay Bearer → fallback con cookie de sesión **admin** como `/api/v1`.
- El router `/raw` se registra en `backend/main.py` **antes** del `StaticFiles` de la SPA.

## Campos mínimos para hablar con un modelo configurado (OpenAI)

### Request (alineado con OpenAI Chat Completions)

Campos **mínimos** para una primera implementación útil:

| Campo | Obligatorio | Descripción |
|-------|-------------|-------------|
| `model` | Sí | Puede ser **`llms.name`** (identificador lógico) o **`llms.model_name`** (id en el proveedor, p. ej. `gpt-4o-mini`). |
| `messages` | Sí | Lista de `{ "role": "system"\|"user"\|"assistant"\|"tool", "content": string \| ... }`. MVP: contenido texto. |

Campos **opcionales** recomendados en la misma versión o inmediatamente después:

| Campo | Notas |
|-------|--------|
| `temperature` | Si viene en el body, usar; si no, default desde fila `llms.temperature` o default fijo (p. ej. 1.0). |
| `max_tokens` | Acotar salida; combinar con `max_output_tokens` del LLM si está definido. |
| `stream` | `false` en MVP; `true` en fase 2 (SSE). |
| `tools` / `tool_choice` | Fase posterior (paridad con proxy). |

### Resolución `model` → configuración almacenada

1. Buscar `LLM` por `name == request.model` **o**, si no hay fila, por `model_name == request.model`; comprobar `enabled == true` tras resolver.
2. Si no existe: **404** (mensaje alineado con proxy: modelo no encontrado).
3. Si `provider` no es el soportado en MVP: **400** o **501** con mensaje claro.
4. Construir llamada al proveedor con:
   - **`model_name`**: id del modelo en OpenAI (p. ej. `gpt-4o-mini`).
   - **`api_key`**: desde BD (nunca loguear en claro).
   - **`base_url`**: opcional; default `https://api.openai.com/v1` si vacío.

## ¿LangGraph?

| Opción | Cuándo |
|--------|--------|
| **Sin LangGraph (MVP)** | Un único paso: request → LLM → response. Es lo que necesitas para “como chat completions”. |
| **Con LangGraph (fases posteriores)** | Flujos con nodos, ramas, herramientas con estado, reintentos, human-in-the-loop — paridad con “agentes” del stack grande. |

**Implementación actual:** se usa un grafo **mínimo** (un nodo `call_openai`) para dejar el hook de orquestación sin acoplar el routing HTTP al SDK; no implica agentes multi-paso. Para flujos complejos, ampliar el grafo en `langgraph_chat.py`.

## Librerías y versiones

### Opciones para la llamada al proveedor

| Enfoque | Pros | Contras |
|---------|------|---------|
| **`openai` (SDK oficial)** | Mantenido por OpenAI, tipos claros, streaming nativo después. | Acoplamiento a OpenAI; otros proveedores = otro SDK o capa. |
| **LiteLLM** (`litellm`) | Misma API unificada que usa el proxy de SofIA; facilita multi-proveedor después. | Dependencia más pesada; revisar pin de versión. |
| **`httpx` manual** | Control total, imagen Docker ligera. | Más código y mantenimiento (streaming, errores, formato). |

**Recomendación MVP OpenAI-only:** SDK **`openai`** (async) **o** **LiteLLM** si se quiere alinear código/mental model con el proxy desde el día 1. Documentar la elección en `requirements.txt` con rangos acotados (p. ej. `openai>=1.0,<2` o la versión LTS estable que apruebe el equipo).

### Runtime

- Alineado con **Dockerfile** actual de gratiamesh: **Python 3.13** (Alpine). Cualquier librería debe soportar 3.13 o documentar pin inferior.
- **FastAPI** / **Pydantic v2** ya presentes — reutilizar modelos Pydantic para el body compatible OpenAI.

## Separación de responsabilidades (propuesta de paquetes)

```
backend/
  api/
    raw_chat.py          # Router FastAPI: POST /raw/v1/chat/completions (o mount con prefix)
  schemas/
    openai_chat.py       # CompletionRequest / Message (subset OpenAI)
  services/
    llm_resolve.py       # name → LLM row, validación enabled/provider
    openai_completion.py # Orquesta: build params → call provider → map response
  providers/
    openai_provider.py   # Detalle: SDK/httpx solo OpenAI (interfaz clara para futuros providers)
```

- **`llm_resolve`**: única fuente de verdad para “¿puede este `model` usarse?”.
- **`openai_provider`**: no conoce HTTP; solo `complete(...) -> dict` en forma OpenAI.
- **`raw_chat`**: autenticación, logging, trazas, no lógica de proveedor.

## Autenticación para `/raw`

El proxy usa **Bearer API Key** (Keycloak). En gratiamesh hay varias opciones coherentes:

1. **MVP interno**: solo **sesión admin** (cookie) para pruebas desde la misma UI — rompe compatibilidad con `curl` sin cookie.
2. **Recomendado para paridad “cliente”**: introducir **API key** (tabla o campo en usuario) y validar `Authorization: Bearer` en rutas `/raw/*`, independiente del CRUD vía cookie.
3. **Híbrido**: `/raw` acepta Bearer **o** cookie de sesión admin.

El documento de implementación concreta debe fijar una opción y documentarla en OpenAPI.

## Montaje de rutas en FastAPI

- Opción A: **Sub-app** o `APIRouter` con `prefix="/raw"` y rutas `/v1/chat/completions`.
- Opción B: **root_path** solo en reverse proxy (menos portable en contenedor único).

Recomendación: **Router con prefix `/raw`** en la misma app que sirve la SPA, coherente con URLs del proxy (`/raw/v1/...`).

**Middleware:** las rutas `/raw/*` pueden quedar **fuera** del middleware actual que exige admin en todo `/api/v1/*`, sustituyendo por validación Bearer; o requerir admin si se usa solo cookie — decisión de producto.

## Fases sugeridas

| Fase | Contenido |
|------|-----------|
| **F0** | Documento + spike: una llamada real a OpenAI con un `LLM` de prueba. |
| **F1** | `POST /raw/v1/chat/completions` sin stream; validación `model`; solo `provider=openai`; respuesta OpenAI-like. |
| **F2** | Streaming SSE (`stream: true`). |
| **F3** | API key para `/raw` (paridad con clientes tipo `curl`). |
| **F4** | Herramientas (`tools`) / normalización como proxy (si aplica). |
| **F5** | Otros endpoints `/raw/v1/*` (embeddings, models list filtrado, etc.). |
| **F6** | LangGraph u orquestación avanzada solo si hay requisito de agente. |

## Tests

- Tests de integración con **mock** de API OpenAI (respuesta fija) y BD en memoria.
- Casos: modelo inexistente (404), deshabilitado (403), éxito 200, body mínimo `model` + `messages`.
- Opcional: contrato snapshot JSON de respuesta (estructura `choices[0].message`).

## Criterios de aceptación (F1)

1. Con un LLM `enabled` con `name=my-openai`, `provider=openai`, `model_name=gpt-4o-mini`, `api_key` válido, un `POST /raw/v1/chat/completions` con `"model": "my-openai"` y `messages` devuelve **200** y JSON con forma de chat completion OpenAI.
2. El mismo cliente que usa SofIA con path `/raw/v1/chat/completions` puede apuntar a gratiamesh **cambiando solo base URL** (salvo auth si aún no hay API key).
3. No se registran secretos en logs.

## Referencias en el repo

- `proxy/docs/endpoints/chat-completions.md` — contrato y ejemplos.
- `proxy/src/main.py` — registro de rutas y prefijo.
- `proxy/src/endpoints/chat_completions.py` — comportamiento completo (referencia, no copia literal).
- `gratiamesh/backend/models/llm.py` — esquema de configuración.
- `gratiamesh/TODO.md` — secciones 2–4 (proxy, LLMs, chat/router).

## Riesgos

- **Seguridad**: `api_key` en SQLite — cifrado en reposo deseable a medio plazo (fuera de MVP).
- **Compatibilidad**: diferencias menores entre respuesta normalizada y OpenAI exacta — documentar campos opcionales no soportados al inicio.

---

*Última actualización: F1 implementado con OpenAI SDK + LangGraph (grafo mínimo); streaming y herramientas en fases posteriores.*
