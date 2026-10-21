# PLAN_FIRST_RUN_WIZARD.md — Wizard de primer arranque

> **Estado:** implementado. La entrevista arranca en inglés y sigue el idioma del admin si responde en otro.
> **Relación:** [`PLAN_ADOPTION_ONE_COMMAND.md`](PLAN_ADOPTION_ONE_COMMAND.md) (F4), [`PLATFORM_ASSISTANT.md`](PLATFORM_ASSISTANT.md), [`CONFIG_IMPORT_EXPORT_PLAN.md`](CONFIG_IMPORT_EXPORT_PLAN.md).
> **Secretos de arranque:** `JWT_SECRET`, `GRATIA_DATA_KEY`, `AI_MEMORY_TOKEN_PEPPER`, `AI_MEMORY_ROOT_TOKEN` y `GRATIA_MCP_PUBLISH_KEY` siguen fuera de este wizard. Los genera el instalador, con los mismos nombres en Compose y en Kubernetes.
> **Idioma:** el formulario va en inglés. La entrevista arranca en inglés y cambia si el admin escribe en otro idioma o lo pide. No hay paso de idioma.
> **Eval:** importar un dataset o lanzar un eval no forma parte del wizard. Si el uso primario que describe el admin es evaluación, el plan de configuración lo deja como capítulo posterior en Operate.

## 1. Veredicto

El asistente conduce la configuración después de una puerta corta. No conduce la puerta.

`platformassist.Ensure` crea `gratia-assistant` en cada arranque. Sin un LLM, `llm_id` queda vacío. La contraseña, el proveedor y el probe son un formulario. Cuando el modelo base pasa la barra de capacidades, el formulario lo asigna al asistente y abre la entrevista.

La entrevista hace tres cosas, en este orden:

1. Analiza la salud del entorno y dice si está bien o qué falta.
2. Pregunta el uso primario de Gratia.
3. Entrega un plan de configuración ordenado y empieza el primer paso con el admin (`confirm=true` en cada escritura).

El admin no se queda en una consola vacía sin saber por dónde seguir.

## 2. Recorrido

### 2.1 Salud antes de empezar

`/v2/setup` no muestra el formulario hasta que `GET /health` devuelve `db=ok`, `bifrost=ok` y `storage=ok`. Esa ruta ya hace ping a Postgres, `GET /v1/models` en Bifrost y `HeadBucket` en SeaweedFS. La página reintenta y nombra el servicio que falta.

`/api/v1/ready` solo mira Postgres. No basta como puerta.

El worker y ai-memory no bloquean el formulario. El worker no está en `/health`. ai-memory es opcional (`GET /api/v1/admin/memory/health`). Esos dos salen en el análisis del asistente, como presente o ausente, después del probe.

### 2.2 Redirect de la entrada

`GET /api/v1/auth/me` incluye `setup_required: true` cuando la sesión tiene `settings.manage` y `setup_completed_at` es nulo. `ui.admin_access` también lo tiene el rol readonly; la puerta usa `settings.manage` para no encerrar a esa sesión en un wizard que no puede terminar.

Con `setup_required`:

- `/v2/login` (contraseña y OIDC) y `/app/login` envían a `/v2/setup`. El query `next` no salta el wizard.
- `V2Layout` manda a `/v2/setup` cualquier `/v2/…` distinto de `/v2/login` y `/v2/setup`.
- Una sesión sin `ui.admin_access` sigue en `/app/` y no ve el wizard.

Hoy el login de consola cae en `/v2/` y el layout solo comprueba `ui.admin_access`. Eso es el hueco que cierra este redirect.

### 2.3 Dos pantallas

1. **Contraseña** de quien ha entrado. `root` ya es superadmin (migración `00071`). `PATCH /api/v1/users/me`. No se cierra sin cambiarla. Crear otro superadmin no está en esta pantalla; puede salir en el plan del asistente. Borrar `root` no ocurre (`gm_delete_user` exige `force=true`).
2. **Proveedor, modelo y probe en la misma página.** La API key es un campo de contraseña. Se guarda en el proveedor (sellada en la base) y después se hace probe: `POST /api/v1/llm/test-connection` no acepta `api_key` en el body. Misma página, dos peticiones. Si la barra de abajo pasa, la página asigna ese LLM a `gratia-assistant`. `Ensure` no pisa un `llm_id` ya puesto.

No hay aplazamiento del modelo. Un `llm_id` que ya existía no salta esta página: el wizard solo la deja atrás cuando el probe de esta sesión guarda `model_accepted` en `setup_intent`. Sin eso la entrevista no empieza, y en una instalación limpia el asistente no puede responder. El redirect sigue llevando a `/v2/setup`.

### 2.4 Barra del modelo base

Un solo modelo, el que habla el asistente. Tiene que cumplir todo esto. La metadata sale de Bifrost `GET /v1/models` (`llmgateway.UpstreamModel` + `llmcatalog.InferCapabilities`), no de la heurística por nombre de `listVisionCapableLLMs`.

| Comprobación | Umbral | De dónde sale |
|--------------|--------|----------------|
| No es embeddings | `Capabilities.Embeddings == false` y `gm.type` distinto de embeddings | `architecture.modality` y el extra del LLM |
| Entrada de imagen | `input_modalities` contiene `image` | Catálogo upstream. Si el proveedor no declara modalidades, el modelo no vale como base |
| Contexto | `context_length >= 16384` | Campo `context_length`. Si el catálogo no lo trae, el modelo no vale como base |
| Tool calling | `supported_parameters` incluye `tools` o `tool_choice` | Sin tools el asistente no puede aplicar el plan. Si el catálogo omite el campo, un probe de una tool mínima tiene que responder |
| Probe de chat | `ProbeLLM` con un completion corto, no embedding | El body actual se descarta y no mide tiempo. El wizard mide la llamada |
| Latencia de ese probe | `<= 20000 ms` | El timeout existente de probe es 45 s. Por encima de 20 s el modelo no es la base |

Esos números son el piso de esta validación. Subir el contexto a 32768 es un cambio de umbral, no de diseño.

### 2.5 Entrevista

Empieza solo con el modelo base ya asignado. El formulario sigue en inglés. La entrevista arranca en inglés y, si el admin responde en otro idioma, continúa en ese idioma. Guion:

1. El asistente llama a la salud y la dice en claro: ok, o la lista de lo que falta. `gm_health` (`system.health`) hoy mira versión, Postgres y storage. No mira Bifrost. Hay que ampliarlo para incluir Bifrost (el mismo check que `/health`) y, si el sidecar está configurado, la salud de memoria. Worker: presente o no, sin bloquear.
2. Una pregunta: uso primario de esta instancia.
3. Un plan corto y ordenado (los pasos que ese uso necesita para quedar usable) y ofrece ejecutar el primero. Cada escritura pasa por `gm_*` con `confirm=true` y el diálogo `gmConfirm`.

El plan es la salida de la entrevista. No hay menú fijo de “crea knowledge vacía / importa un dataset / lanza un eval”. Esos pasos aparecen dentro del plan solo si el uso primario los pide, y el eval queda como capítulo posterior, no como acción del wizard.

La entrevista es un chat. El admin no rellena un formulario de uso y plan: responde en el hilo. Al continuar, el servidor guarda la primera respuesta como `primary_use` y el último mensaje del asistente como `plan`. `setup_completed_at` se escribe en ese momento (aunque el primer paso del plan quede pendiente de confirmación). Hasta entonces el redirect sigue activo.

## 3. Cuándo aparece

Columna en el singleton `gratia.app_settings`:

- `setup_completed_at timestamptz` nulo = wizard pendiente.
- `setup_intent jsonb`. El probe escribe `model_accepted`. La entrevista añade `primary_use` y `plan`.

La migración `00108` rellena `setup_completed_at = now()` solo si la base ya estaba en uso:

- el hash de `root` ya no es el de la semilla `00001`, o
- existe alguna fila en `gratia.llm_providers` o `gratia.llms`, o
- existe algún usuario con email distinto de `root`.

Una base recién migrada, con solo `root` / `root` y cero modelos, deja el timestamp nulo. El VPS no entra en el wizard.

`APP_ENV=production|prod` sigue abortando el arranque si la contraseña de `root` sigue siendo `root`. El wizard corre con el proceso en pie (try y dev). Después se puede pasar a `production`.

## 4. Docker, Kubernetes, backup

El estado vive en Postgres. No hay `GRATIA_SETUP_DONE` en el entorno. Compose y el chart leen la misma columna.

| Qué | ¿Viaja al otro entorno? |
|-----|-------------------------|
| `setup_completed_at`, `setup_intent` | Sí, como configuración de producto |
| Nombre del modelo, proveedor, modalidades y contexto guardados | Sí |
| API key del proveedor | Modo A la omite. Modo C la lleva con la passphrase de export |
| Contraseñas de usuario | No |
| JWT, data key, pepper, token raíz, MCP publish key | No. Van con el secreto de plataforma |

## 5. Corte de implementación

| Ítem | Complejidad | Cambio | Riesgo | Superficie | Verificación |
|------|-------------|--------|--------|------------|--------------|
| `setup_completed_at` + `setup_intent` y backfill | S | ~40 LOC SQL | bajo | `migrations/00108_*.sql` | base con LLM no redirige; semilla sí |
| `setup_required` en `/api/v1/auth/me` y redirect en login + `V2Layout` | M | ~120 LOC | medio | `handlers/me.go`, `v2/login.astro`, `app/login.astro`, `V2Layout.astro` | `next` no salta `/v2/setup`; usuario sin admin se queda en `/app/` |
| Espera de `/health` (db, bifrost, storage) antes del formulario | S | ~80 LOC | bajo | `/v2/setup` | Bifrost caído deja la página en espera y no guarda el proveedor |
| Página única proveedor + modelo + probe + barra de capacidades + asignar asistente | L | ~500 LOC | medio | `llmcatalog`, probe con latencia, `/v2/setup`, `make frontend-embed` | embedding, sin imagen, contexto &lt; 16384 o probe &gt; 20 s no asignan `llm_id` |
| Contraseña obligatoria | S | dentro de la misma página de setup | bajo | `PATCH /users/me` | `root`/`root` no sale de la primera pantalla |
| `gm_health` ampliado (Bifrost + memoria si aplica) y guion de entrevista: salud, uso primario, plan | M | ~250 LOC | medio | `tools/platform/actions.go`, prompt del asistente | la primera respuesta nombra el estado de db, storage y bifrost antes de preguntar el uso |
| E2E | M | spec nueva | bajo | `e2e/setup-wizard.spec.ts` | login admin → setup; salud bloqueada; probe que no cumple la barra; probe que sí abre el asistente |

Fuera de este corte: secretos de plataforma, borrar `root`, paso de idioma, import de dataset, lanzar un eval, preguntar TLS o dominio.

## 6. Decisión cerrada en esta revisión

Queda aceptado para implementar, sin hacerlo todavía:

1. Salud de Postgres, Bifrost y storage antes del formulario.
2. Redirect de la entrada admin a `/v2/setup` hasta completar.
3. Proveedor, modelo y probe en la misma página, con la barra de la sección 2.4 (incluye tool calling, porque si no la entrevista no puede configurar).
4. Sin idioma (inglés) y sin eval en el wizard.
5. La entrevista abre con la salud, descubre el uso primario y entrega un plan para empezar.
