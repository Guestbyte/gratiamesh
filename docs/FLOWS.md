# Functional flows

Sequence diagrams in D2. Sources live in `docs/flows/` and PNGs in `docs/assets/`. Regenerate with `make diagrams` (`d2` on PATH; PNG uses `rsvg-convert`).

Static structure is in the C4 model: [`C4.md`](C4.md).

## Chat (`/app`) and `/v1/responses`

A session carries **one** `llm_id` or **one** `agent_id`.

- With a model, `/app` calls `POST /api/v1/chat/sessions/{id}/run`. The API checks quota, stores the message, sends history to Bifrost, and persists the response and usage.
- With an agent, `/app` calls `POST /api/v1/agents/{id}/run?stream=1`. Run detail is in the agents diagram. The browser receives an SSE frame stream.
- `POST /v1/responses` passes through to Bifrost if the public model is an LLM, or enters `agentrun` if it is an agent. The two arrows on the third diagram are alternatives.

![App chat, agent run, and responses API](assets/flow-chat.png)

## Agents

`agentrun` picks the agent mode:

- **leaf**: one eino graph, with its model, RAG, and tools.
- **supervisor**: the model calls **one** specialist in the turn and summarizes.
- **chain**: runs steps in order; each step is another leaf. My Documents only attach to the root agent.
- **external**: not executed.

Before the graph, guardrails, quota, and PII checks apply. The retriever merges agent knowledge with the user’s personal documents, filtered by ACL. The effective toolset respects `agents.tool_policy` (allow/deny by name). High-risk tools may stop at HITL (approval today in Manage → Audit; Operate inbox deferred). An `async` run enqueues `AgentRunJob` and the worker follows the same path.

![Agent run](assets/flow-agents.png)

## Knowledge

Upload and sync (S3, Drive, Git, web, RSS, Microsoft 365) store the object in SeaweedFS and a `pending` document. The worker extracts text (Tika or the internal extractor; OCR has a per-process cap), requests embeddings from the collection model via Bifrost, and stores chunks and vectors. Hybrid search fuses pgvector and FTS with RRF. Manual reindex enqueues `ReindexKnowledgeJob`.

![Knowledge ingest and search](assets/flow-knowledge.png)

## Providers and models

The key lives in `llm_providers`, sealed. The model (`llms`) does not store a key: it points at the provider. `ReconcileBifrostJob` mirrors providers and models in Bifrost. On each call, chat, agent, or eval resolves the key via `ResolveLLMAPIKey`.

![Providers, models, and Bifrost reconciliation](assets/flow-models.png)

## Tools and datasources

Vocabulary **Tools / Skills / Knowledge Bases** and product mapping: [`AGENT_CONTEXT_PRIMITIVES.md`](AGENT_CONTEXT_PRIMITIVES.md).

The catalog supports `mcp`, `platform`, `api`, `sql`, and `rag`. At run time only **mcp** (HTTP `/mcp` to the sandbox) and **platform** (`gm_*` in-process actions) execute. `api`, `sql`, and `rag` are stored but do not enter the graph. If the agent has knowledge, the run adds `search_knowledge` separately from that catalog.

A datasource is a connection: Postgres, Git, S3, or Drive. The probe uses a dialer that blocks unsafe hosts. MySQL is recognized and the probe responds that no driver is available. A data agent (`POST /api/v1/data-agents/{id}/ask`) generates SQL, validates it, runs it, and records the invocation in `data_agent_invocations`. It is not an eino agent.

![Tools bound to an agent, and datasources with data agents](assets/flow-tools-datasources.png)

## Evals

A suite points at an agent or an LLM, with judges, budgets, and a published dataset version. `EvalRunJob` walks rows with a concurrency cap. Judges `exact_match`, `contains`, and `similarity` are local. `llm_adherence` calls the judge LLM via Bifrost. The run stores score, pass, cost, and latency.

![Evaluation suite run](assets/flow-evals.png)

## Jobs

API and schedulers insert into `background_jobs`. The worker runs `ClaimNext` with `SKIP LOCKED`, heartbeats every 15s, and executes the kind: ingest, reindex, agent run, eval, Bifrost reconcile, outbound webhook, memory, HNSW, objects, and the rest declared in `internal/jobs/workers.go`.

If the heartbeat updates no row, the worker cancels that job. The reaper returns orphan or stale `running` rows to `pending`. A permanent error, or exhausted retries, go to the DLQ. Those three outcomes do not happen at once.

![Job queue and three failure outcomes](assets/flow-jobs.png)

## Webhooks

**Inbound.** `POST /api/v1/hooks/{id}` does not use JWT. The API checks allowlist, rate, HMAC signature, and idempotency and writes `webhook_deliveries`. `agent_prompt` enqueues `AgentRunJob` and responds 202. `tool_invoke` calls `tools.Invoke` and responds 200. A trigger uses a single `action_type`.

**Outbound.** A platform event (`agent_run.completed`, reindex, failed job, audit, quota, and the rest in `webhooks.AllOutboundEvents`) finds subscriptions. Each match enqueues `WebhookDeliveryJob`. The worker POSTs with signature and marks `succeeded`, retry, or `dead`.

![Inbound and outbound webhooks](assets/flow-webhooks.png)