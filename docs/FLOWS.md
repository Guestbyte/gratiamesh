# Flujos funcionales

Diagramas de secuencia en D2. La fuente está en `docs/flows/` y el PNG en `docs/assets/`. Se regeneran con `make diagrams` (`d2` en el PATH; el PNG usa `rsvg-convert`).

La estructura estática está en el modelo C4: [`C4.md`](C4.md).

## Chat (`/app`) y `/v1/responses`

Una sesión lleva **un** `llm_id` o **un** `agent_id`.

- Con modelo, `/app` llama a `POST /api/v1/chat/sessions/{id}/run`. La API comprueba la cuota, guarda el mensaje, manda el historial a Bifrost y persiste la respuesta y el usage.
- Con agente, `/app` llama a `POST /api/v1/agents/{id}/run?stream=1`. El detalle del run está en el diagrama de agentes. La respuesta al navegador es un frame SSE.
- `POST /v1/responses` hace passthrough a Bifrost si el modelo público es un LLM, o entra en `agentrun` si es un agente. Las dos flechas del tercer diagrama son alternativas.

![Chat de la app, run de agente y API responses](assets/flow-chat.png)

## Agentes

`agentrun` elige el modo del agente:

- **leaf**: un grafo eino, con su modelo, su RAG y sus tools.
- **supervisor**: el modelo llama a **un** especialista en el turno y resume.
- **chain**: ejecuta los pasos en orden; cada paso es otro leaf. Mis Documentos solo entran en el agente raíz.
- **external**: no se ejecuta.

Antes del grafo se aplican guardrails, cuota y el chequeo de PII. El retriever junta el knowledge del agente con los documentos personales del usuario, filtrados por ACL. El toolset efectivo respeta `agents.tool_policy` (allow/deny por nombre). Las tools de riesgo pueden parar en HITL (aprobación hoy en Manage → Audit; bandeja Operate postergada). Un run `async` encola `AgentRunJob` y el worker repite el mismo camino.

![Run de un agente](assets/flow-agents.png)

## Knowledge

El upload y los sync (S3, Drive, Git, web, RSS, Microsoft 365) dejan el objeto en SeaweedFS y un documento `pending`. El worker extrae el texto (Tika o el extractor interno; el OCR tiene tope por proceso), pide embeddings al modelo de la colección vía Bifrost y guarda chunks y vectores. La búsqueda híbrida fusiona pgvector y FTS con RRF. Un reindex manual encola `ReindexKnowledgeJob`.

![Ingesta y búsqueda de knowledge](assets/flow-knowledge.png)

## Providers y modelos

La clave vive en `llm_providers`, sellada. El modelo (`llms`) no guarda clave: apunta al provider. `ReconcileBifrostJob` espeja providers y modelos en Bifrost. En cada llamada, chat, agente o eval resuelven la clave con `ResolveLLMAPIKey`.

![Providers, modelos y reconciliación con Bifrost](assets/flow-models.png)

## Tools y datasources

Vocabulario **Tools / Skills / Knowledge Bases** y mapeo al producto: [`AGENT_CONTEXT_PRIMITIVES.md`](AGENT_CONTEXT_PRIMITIVES.md).

El catálogo admite `mcp`, `platform`, `api`, `sql` y `rag`. En el run solo se ejecutan **mcp** (HTTP `/mcp` al sandbox) y **platform** (acciones `gm_*` en proceso). `api`, `sql` y `rag` se guardan y no entran en el grafo. Si el agente tiene knowledge, el run añade `search_knowledge` aparte de ese catálogo.

Un datasource es una conexión: Postgres, Git, S3 o Drive. El probe usa un dialer que bloquea hosts inseguros. MySQL está reconocido y el probe responde que no hay driver. Un data agent (`POST /api/v1/data-agents/{id}/ask`) genera SQL, lo valida, lo ejecuta y deja la invocación en `data_agent_invocations`. No es un agente eino.

![Tools asignadas a un agente, y datasources con data agents](assets/flow-tools-datasources.png)

## Evals

Una suite apunta a un agente o a un LLM, con judges, budgets y una versión publicada del dataset. `EvalRunJob` recorre las filas con un tope de concurrencia. Los jueces `exact_match`, `contains` y `similarity` son locales. `llm_adherence` llama al judge LLM por Bifrost. El run guarda score, pass, coste y latencia.

![Run de una suite de evaluación](assets/flow-evals.png)

## Jobs

API y schedulers insertan en `background_jobs`. El worker hace `ClaimNext` con `SKIP LOCKED`, late el heartbeat cada 15s y ejecuta el kind: ingest, reindex, agent run, eval, reconcile de Bifrost, webhook saliente, memoria, HNSW, objetos, y el resto declarado en `internal/jobs/workers.go`.

Si el heartbeat no actualiza ninguna fila, el worker cancela ese job. El reaper devuelve a `pending` un running huérfano o stale. Un error permanente, o los intentos agotados, van a la DLQ. Esos tres desenlaces no ocurren a la vez.

![Cola de jobs y los tres desenlaces de fallo](assets/flow-jobs.png)

## Webhooks

**Entrada.** `POST /api/v1/hooks/{id}` no lleva JWT. La API comprueba allowlist, rate, firma HMAC e idempotencia y escribe `webhook_deliveries`. `agent_prompt` encola `AgentRunJob` y responde 202. `tool_invoke` llama a `tools.Invoke` y responde 200. Un trigger usa un solo `action_type`.

**Salida.** Un evento de plataforma (`agent_run.completed`, reindex, job fallido, audit, cuota, y los demás de `webhooks.AllOutboundEvents`) busca suscripciones. Cada coincidencia encola `WebhookDeliveryJob`. El worker hace un POST firmado y marca `succeeded`, reintento o `dead`.

![Webhooks de entrada y de salida](assets/flow-webhooks.png)
