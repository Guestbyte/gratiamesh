# Plan: tracing temporal de agentes (estilo Foundry Trace)

> **Estado:** propuesto (2026-10-28). No implementado.
> **Prioridad:** media. Depuración de un agente concreto, no observabilidad de plataforma.
> **Refs:** [`PUBLIC_ROADMAP.md`](../PUBLIC_ROADMAP.md) · Foundry [trace concept](https://learn.microsoft.com/en-us/azure/foundry/observability/concepts/trace-agent-concept) · [Trace Replay](https://learn.microsoft.com/en-us/azure/foundry/observability/how-to/trace-agent-replay)

Una traza es el registro ordenado de un turno: petición, cada llamada al LLM, cada tool, cada retrieval y cada delegación, con tiempo, tokens y coste. Sirve para ver dónde un agente repite la misma tool sin avanzar.

| | |
|---|---|
| Complejidad | `L` (F1). F2 es `S` y no entra hasta que el árbol de F1 no se lea. |
| ~LOC | ~700–900 (migración + `agentrun` + 2 handlers + página Operate + interruptor en el editor) |
| Riesgo | medio (payloads con prompts y resultados de tools; no el camino de chat en sí) |
| Superficie | `migrations/`, `agents/runtrace.go`, `llmgateway/chatmodel*.go`, `agentrun/`, `handlers/`, `jobs/retention_purge.go`, `edit.astro`, página Operate |
| Dependencias | precios ya cargados en `app_settings.model_prices` (si faltan, la traza enseña tokens y coste vacío) |
| Verificación | test del JSON (redacción, tope, `trace_until` caducado) + armar/desarmar en handler |

## Dónde va en la UI

Dos sitios, cada uno con un trabajo.

1. **Encender y apagar: editor del agente**, columna derecha de `/admin/build/agents/edit`, encima de la zona de peligro. Presets 15 min / 1 h / 4 h, cuenta atrás, botón de apagar y enlace «Ver trazas». El admin está en esa ficha cuando decide depurar ese agente. El formulario no cabe un árbol de spans.

2. **Leer la traza: página nueva** Operate → **Traces**, `/admin/operate/traces`, al lado de Agent runs en el rail (`AdminLayout.astro`). Lista filtrable por agente; al abrir una fila, árbol de spans con duración, tokens, coste e input/output. El editor enlaza `?agent=<id>`.

Agent runs (`/admin/operate/runs`) se queda como está: resumen siempre activo de runs async (tools + knowledge, tope 64 KiB). Mezclar ahí el volcado de depuración o bien hincha cada run o esconde el modo debug.

No hace falta la vista «replay» de Foundry (pestaña User + barras animadas). Un árbol expandible con los mismos datos responde a la pregunta.

## Qué hay hoy

| Pieza | Qué guarda | Hueco |
|-------|------------|--------|
| `agents.RunTrace` | En memoria, por turno: knowledge hits y `ToolExecutionHit` (nombre, args, result, latencia, MCP) | No hay spans de LLM. El flag de doom-loop se calcula en `CheckDoomLoop` y no se persiste. |
| `agent_run_traces` (mig. `00098`) | JSON del run **async**: ≤50 tools, texto 2 KiB, 64 KiB, secretos redactados | Chat, playground, `/v1/chat/completions` y `/v1/responses` no insertan fila. |
| Operate → Agent runs | Tabla + diálogo de tools y knowledge | Sin tiempos de LLM, sin tokens por paso, sin coste, sin el sitio donde empezó el bucle. |
| `llmgateway.RecordUsage` | Suma tokens de todas las llamadas del turno (`chatmodel.go`, `chatmodel_stream.go`) | Un total, no un paso. |
| `eval.UsageCostUSD` + `model_prices` | USD si el admin cargó la tarifa del `model_name` | Solo Eval y el estimador del editor. |
| OTel → Langfuse / LangSmith | Spans si hay env | UI externa. La consola tiene que funcionar solo con Postgres. |
| `tool_invocations` | Auditoría (hash + preview) | No es un árbol del turno. |

`agentrun.Run` ya cuelga el `RunTrace` del context de todos los modos (leaf, supervisor, chain). El gancho de captura es ese context, no un tracer nuevo.

## Comportamiento

### Armar (caduca solo)

- Columna `agents.trace_until timestamptz null`.
- `POST /api/v1/agents/{id}/trace` con `{ "minutes": 15 | 60 | 240 }` sustituye la ventana. Tope 4 h. Permiso `agents.update`.
- `DELETE` en la misma ruta pone `null` (apagado ya).
- Activo solo si `trace_until > now()` **al empezar el turno**. No hay job que «desactive»: un timestamp pasado es off. La UI trata un valor pasado como apagado.
- Con el tracing apagado no cambia nada: el resumen de `agent_run_traces` sigue igual.

### Qué se graba solo con la ventana abierta

Un documento por turno (chat, playground, responses, run async). Spans en orden:

| Kind | Origen | Campos |
|------|--------|--------|
| `request` | entrada del runner | source, texto de usuario truncado |
| `llm` | al lado de `RecordUsage` en Generate y en el stream | model, latencia, prompt/completion tokens, coste, preview de mensajes |
| `tool` | `RecordToolExecution` | args, result, latencia, `tool_type`, MCP server/command, `doom_loop` |
| `knowledge` | `RecordKnowledgeDocs` | vía (preinject/tool), id, score, nº de chunks, preview truncado |
| `delegate` | span de sub-agente que ya existe en `agentrun/tools.go` | nombre, duración, estado |

Una tool HTTP o MCP ya es un span `tool` con args y result. No hace falta otro probe de «cada request HTTP de dentro».

Coste por span `llm`: `eval.UsageCostUSD` con `app_settings.model_prices`. Sin tarifa → `cost_usd: null` y los tokens se muestran igual. La cabecera suma tokens y el coste de los spans que sí tienen tarifa.

Bucle: si `CheckDoomLoop` devuelve blocked, ese hit lleva `doom_loop: true`. La página marca ese span. Ahí empezó la repetición (misma tool, mismos args).

### Dónde se persiste

Tabla nueva `agent_debug_traces`, no ampliar el tope de `agent_run_traces` (ese tope protege el resumen de siempre, y el chat no tiene fila en `agent_runs`).

- `id`, `agent_id`, `user_id`, `session_id` null, `source`, `started_at`, `duration_ms`, `status`, `tokens_in`, `tokens_out`, `cost_usd` null, `doom_loop`, `spans jsonb`
- `CHECK (octet_length(spans::text) <= 524288)`
- índice `(agent_id, started_at DESC)`
- misma redacción que `agentrun/trace.go` (`redactTraceText`)
- purga a los 7 días dentro de `PurgeProductRetention` (ventana fija; sin setting nuevo)

El hook de LLM no puede vivir en `agents` llamado desde `llmgateway`: `agents` ya importa `llmgateway`. Un callback en context definido en `llmgateway` (`WithLLMHook`), instalado por `agentrun.Run` solo si `trace_until` está vigente, y `RunTrace` appendea el span. Sin paquete nuevo.

Lectura: `GET /api/v1/agents/{id}/debug-traces` y `GET /api/v1/debug-traces/{id}`. Permiso `agents.read`. No el `user_id` del run: es una herramienta de admin y el turno puede ser de otro usuario.

## Fases

**F1 — armado, captura y panel.** Migración, POST/DELETE de la ventana, hook LLM + flag `doom_loop`, insert de `agent_debug_traces` desde `agentrun.Run` cuando la ventana está abierta (cubre chat, responses y async), lista y detalle en Operate, interruptor en el aside del editor. Árbol de `<details>`, no waterfall.

**F2 — solo si F1 no se lee.** Barras de duración (CSS, sin librería) y anidación visual delegate → hijos. El dato ya está en F1.

## Fuera de alcance

- Replay animado y pestaña «vista del usuario» de Foundry.
- Sustituir Langfuse/OTel o guardar spans en otra base.
- Tracing siempre encendido con payloads completos.
- Telemetría de agentes que no corren en Gratia ([`PLAN_EXTERNAL_AGENT_TELEMETRY.md`](PLAN_EXTERNAL_AGENT_TELEMETRY.md)).
- Sincronizar tarifas desde el proveedor. Si no hay `model_prices`, el coste sale vacío.
- Tabla de spans por fila. Un JSON por turno basta hasta que una traza choque con 512 KiB de forma habitual; entonces se parte.

## Verificación al implementar

- `buildDebugTrace` redacta `api_key` / `Bearer`, corta al tope y omite el insert si `trace_until` es nulo o pasado.
- Handler: 15 min sustituye una ventana previa; DELETE la borra; minutos distintos de 15/60/240 → 400.
- Un turno de playground con la ventana abierta deja spans `request`, `llm` y, si el agente llama tools, `tool`. Con la ventana cerrada no hay fila nueva en `agent_debug_traces`.
