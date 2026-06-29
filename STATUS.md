# Estado Actual — GratiaMesh

> Última actualización: **2026-06-29**
> Migraciones Goose: **00029** · Stack: Go 1.25 + Bifrost + PostgreSQL 17 + Tika + SeaweedFS
> Rama activa de desarrollo: `feat/graph-fase4-text-extraction` (Fase 4 graph memory, ver `docs/GRAPH_MEMORY_PLAN.md` §Fase 4)
> PRs abiertos: `feat/rag-fase2-adk-streaming` (RAG Fase 2 + ADK streaming + login audit) — pendiente merge a `main`

## TL;DR

- **Stack local:** `make dev` → API `:8080`, UI HMR `:4321`, login `root` / `root`
- **Monolito Go** con UI Astro embebida (`make frontend-embed` antes de probar `:8080` sin HMR)
- **Knowledge:** `files`, `s3`, `drive`, **`git`**, **`web`**, **`rss`**, **`graph`**, **`microsoft365`** (SharePoint Graph; graph = memoria relacional sin Tika)
- **Agentes:** tipos `leaf` / `chain` / `supervisor` / `external` + `orchestration_config` (00017) + `rag_mode` per-agent (00028) + Eino ADK runtime con `ChatModelAgent + AgentTool`
- **Chat OpenAI-compatible:** `/v1/chat/completions` con multimodal (texto + `image_url` base64/http/https), tool-calling conforme OpenAI y SSE stream con `usage`
- **Usage / tokens:** `gratia.usage_log` alimenta dashboard, acordeones LLM/usuario y métricas chat — tokens_in/tokens_out se persisten correctamente en los tres paths (`raw`, `session`, `agent`)
- **Observabilidad:** Langfuse OTLP (opt-in) con input/output en trazas chat y agent run · Prometheus `/metrics` con `rag_*` counters (Fase 2 RAG) · login_audit estructurado en cada POST `/api/v1/auth/login`
- **Roadmap fuentes:** [`docs/KNOWLEDGE_SOURCES_PLAN.md`](docs/KNOWLEDGE_SOURCES_PLAN.md)

---

## Avance reciente (2026-06-26) — PR `feat/rag-fase2-adk-streaming`

| Área | Entregado |
|------|-----------|
| **RAG Fase 2 — Cohere reranker stub** | `llmgateway/reranker_cohere.go` con `NewCohereRerankerFromEnv` (no-op cuando falta `COHERE_API_KEY`). Tests cubren no-key fallback, request/response roundtrip con httptest, 401 y empty-docs. Pendiente: wiring en `BuildRetriever` + ampliar pool a `candidateK=50`. |
| **RAG — métricas Prometheus** | `metrics/rag.go` expone `rag_retrieval_requests_total`, `rag_retrieval_errors_total`, `rag_reranker_requests_total`, `rag_reranker_errors_total`, `rag_reranker_degraded_total`, `rag_retrieval_doc_runs_total`, `rag_retrieved_docs_kept`, `rag_candidate_pool_docs_total` + `rag_avg_kept_per_run`, `rag_avg_pool_per_run`, `rag_avg_pool_to_kept_ratio`. `EinoHybridRetriever.Retrieve` los bump-ea en cada llamada (incl. fallback topK al fallar el reranker). `handlers/metrics.go` añade `WriteRAGPrometheus` al `/metrics`. |
| **RAG — helpers precision@k** | `retrieval/eval.go`: `PrecisionAtK(docs, expectedIDs, k)`, `ContainsAnyGroundTruth`, `NormalizeGroundTruthTokens(raw)`. Base para evaluation harness; tests dedicados. |
| **ADK Streaming SSE** | `agentrun.Options.Stream` + `Emit` + `Result.Streamed`. `adk_runner.go` configura `RunnerConfig.EnableStreaming=true` cuando el cliente pide SSE y reenvía cada delta de Assistant al cliente. Router deshabilita streaming por upstream bug en re-assembly de tool_call fragments (entrega single-frame). Leaf streaming funcional. `BifrostChatModel.Stream` propaga `tool_calls` en deltas y `assistant.tool_calls` se inyectan en `ChatRequest` (fix crítico para el router Eino sobre openrouter/m3). |
| **Login audit estructurado** | `middleware/auth_logger.go` envuelve `POST /api/v1/auth/login` y emite `login_audit outcome=… user_id=… latency_ms=… email=…`. 8 outcomes (`success`, `invalid_body`, `missing_credentials`, `user_not_found`, `hash_error`, `invalid_password`, `db_error`, `token_error`). Redactor anti log-injection: email se emite **al final** y cualquier `=` se sustituye, así un email malicioso no puede inyectar campos extra. Test `TestLoginAuditLogger_LogInjectionAttempt` verifica que un email con `\n` + `outcome=admin` solo produce una línea y un campo `outcome=`. |

---

## Avance reciente (2026-06-23)

| Área | Entregado |
|------|-----------|
| **Chat multimodal (vision)** | `POST /v1/chat/completions` parsea `content` OpenAI-style (array con `text` + `image_url`) y lo propaga al LLM vía `UserInputMultiContent`. Soporta `image_url` con URL http(s) y `data:<mime>;base64,...`. Compatible con Roo Code, Open WebUI, etc. |
| **Tool-calling fallback (anti-loop)** | Cuando el agente devuelve texto pero el caller declaró tools, el handler inyecta un `attempt_completion` con el texto como `result` y fija `finish_reason=tool_calls` para evitar el loop "did not use a tool" en clientes tipo Roo Code ≥ 3.54. Si no hay tools declaradas, `finish_reason=stop` como antes. |
| **Agent empty-completion fallback** | Errores upstream del LLM (`no choices in completion response`, 502/504 de Bifrost/OpenRouter) ahora devuelven HTTP 200 con mensaje legible ("Chat Assistant could not answer…") en vez de 502, evitando retry-loop en Roo Code / Continue / aider. Sentinel errors nuevos: `agentrun.ErrEmptyCompletion`, `ErrLLMUpstream`. |
| **Usage tokens en agent path (dashboard)** | `UsageAccumulator` ahora se ata al ctx del handler principal, no dentro de `runAgentChatCompletions`. Las filas de `usage_log` con `source='agent'` ahora muestran `tokens_in`/`tokens_out` reales en Recent Activity (antes salían siempre 0). |
| **Chat logging enriquecido** | `logChatStart`, `logChatSuccess`, `logChatFailure`, `logChatAgentSuccess`, `logChatUpstreamIssue` loggean user/model/stream/messages/tools/temperature/max_tokens/user_agent/client_ip/preview del último user msg + finish_reason + tool_calls + response_preview. Actividad del chat ya era ruidosa; ahora es diagnóstica. |
| **Retriever logging mejorado** | `agents/supervisor` loggea `query_chars`, `docs`, `context_chars` y `knowledge_ids` por retrieval — base para diagnosticar "context too long" en RAG. |

### Migraciones nuevas

| ID | Contenido |
|----|-----------|
| **00025** | `chat_messages`: columnas de telemetría (kind, finish_reason, latency_ms, token counts, etc.) |
| **00026** | Enhanced chat telemetry (metadata + reasoning) |
| **00027** | `usage_log.source` admite `'agent'` (además de `'raw'` / `'session'`) |

---

## Avance reciente (2026-06-05)

| Área | Entregado |
|------|-----------|
| **Microsoft 365 / SharePoint** | Migración 00024, Graph client (app-only), probe + sync worker + schedule, UI wizard en `/knowledge` |
| **Graph memory (MVP)** | Migración 00023, tools + async mutations, UI Graph |
| **Fuente RSS** | Migración 00022, probe (`rss-probe`), sync worker (`sync-rss`), handlers, UI selector/campos/sync en `/knowledge` |
| **Tokens Bifrost → dashboard** | Parseo de `usage` en respuestas JSON y SSE; KPI `chat_tokens_24h` y Recent Activity con datos reales tras chat |
| **Fuente Git** | Migración 00018, probe, sync worker, handlers, UI en `/datasources` y `/knowledge` |
| **Orquestación agentes** | Migración 00017, supervisor/chain/leaf, delegación vía tools, prompts RAG |
| **Langfuse I/O** | Generaciones con input/output en chat completions y session run |
| **Index runs / degraded** | Historial de reindex (00013–00014), estado `degraded` en knowledge (00016) |

### Operativa dev
- Tras **nuevas migraciones** o cambios en `queries/*.sql`: `make sqlc-generate` y reinicio de `gratiamesh` (Air no recompila si sqlc queda desincronizado → endpoints nuevos pueden devolver **404**).
- UI en `:8080`: `make frontend-embed` (o `:4321` con proxy al API).
- Tokens en filas anteriores a 2026-06-23 pueden seguir en **0** (requests previas al fix SSE + fix accumulator); el tráfico nuevo registra counts correctos.
- **Métricas RAG** (`/metrics`): tras mergear `feat/rag-fase2-adk-streaming` aparecen `rag_retrieval_requests_total`, `rag_reranker_requests_total`, `rag_reranker_degraded_total`, `rag_avg_kept_per_run`, `rag_avg_pool_per_run`, `rag_avg_pool_to_kept_ratio`.
- **Login audit** (`login_audit` en stdout): cada `POST /api/v1/auth/login` emite una línea con `outcome=` (uno de 8 valores); monitorizar `outcome=invalid_password` y `outcome=user_not_found` para detectar brute force.

---

## Features por dominio

### Auth y usuarios

| Feature | Estado |
|---------|--------|
| Login JWT + cookie | ✅ |
| CRUD usuarios admin | ✅ |
| API key por usuario + regenerar | ✅ |
| Actividad chat por usuario (usage_log) | ✅ UI + API |
| `login_audit` estructurado (PR `feat/rag-fase2-adk-streaming`) | 🟡 middleware listo, pendiente extender a `register`/`logout` |

### LLM / Bifrost

| Feature | Estado |
|---------|--------|
| CRUD LLM + sync Bifrost | ✅ |
| Playground `/llms` (stream/non-stream) | ✅ |
| Usage por LLM | ✅ API + acordeón UI |
| Embeddings vía Bifrost | ✅ |

### Chat y agentes

| Feature | Estado |
|---------|--------|
| Chat sesiones + adjuntos | ✅ |
| `POST /v1/chat/completions` (OpenAI-compatible) | ✅ |
| Multimodal `content` array (text + `image_url`) | ✅ base64 + http/https (vision requiere LLM con vision capability) |
| Tool-calling fallback (`attempt_completion` anti-loop) | ✅ Roo Code ≥ 3.54 / OpenAI tool semantics |
| Agent empty-completion fallback (HTTP 200, no 502) | ✅ ErrEmptyCompletion / ErrLLMUpstream |
| Agent run sync + SSE opcional | ✅ |
| Supervisor / chain / leaf | ✅ |
| Eino ADK runtime (`ChatModelAgent + AgentTool`) | ✅ leaf + router; router sobre minimax-m3 |
| `rag_mode` per-agent (`always` / `tool_only` / `auto`) | ✅ migración 00028 |
| Usage tokens en agent runs | ✅ (acumulado por request; `usage_log.source='agent'`) |
| Streaming `usage` chunk en SSE (OpenAI-spec) | ✅ para agent path |
| Streaming token-by-token Eino ADK | 🟡 leaf OK; router single-frame por bug upstream en tool_call fragment re-assembly (PR `feat/rag-fase2-adk-streaming`) |

### Knowledge (RAG)

| `source_type` | Sync | Probe | UI |
|---------------|------|-------|-----|
| `files` | upload | — | ✅ |
| `s3` | ✅ schedule | ✅ | ✅ |
| `drive` | ✅ schedule | ✅ | ✅ |
| `git` | ✅ worker | ✅ | ✅ |
| `web` | ✅ worker | ✅ | ✅ |
| `rss` | ✅ worker | ✅ | ✅ |
| `graph` | — (CRUD + async mutations) | traverse probe | ✅ |
| `microsoft365` | ✅ worker + schedule | ✅ | ✅ |

Pipeline documentos: Tika → chunk 800/100 → embed → pgvector · reindex · index run history · status `degraded`.  
Pipeline graph: nodos/aristas en PG · tools sync + `GraphMutationJob` · sin Tika ni chunks.

Pipeline retrieval: `EinoHybridRetriever` con **búsqueda híbrida (vector + léxica) + fusión RRF** · `rag_mode` por agente (`always` / `tool_only` / `auto`) · reranker Cohere stub (no-op sin `COHERE_API_KEY`) instrumentado con counters Prometheus (`rag_*_total` + `rag_avg_*_per_run`). Helpers `PrecisionAtK` / `ContainsAnyGroundTruth` listos para evaluation harness (PR `feat/rag-fase2-adk-streaming`).

### Dashboard y métricas

| Endpoint / UI | Descripción |
|---------------|-------------|
| `GET /api/v1/dashboard/stats` | KPIs (incl. `chat_tokens_24h`, ventana configurable) |
| `GET /api/v1/dashboard/activity` | Recent Activity (filtros user/model/status) |
| `GET /api/v1/metrics/chat` | Agregados chat |
| `GET /api/v1/llm/{id}/usage` | Stats + últimas N filas de `usage_log` por LLM |
| `GET /api/v1/users/{id}/usage` | Stats + últimas N filas por usuario |

Fuente de verdad tokens: tabla **`gratia.usage_log`** (`source`: `raw` \| `session` \| `agent`). Bifrost `/api/usage` no está cableado al dashboard.

### Observabilidad

| Componente | Estado |
|------------|--------|
| OpenTelemetry + Prometheus | ✅ (`make dev-observability`) |
| Langfuse OTLP | ✅ opt-in (`LANGFUSE_*`) |
| Trazas chat con prompt/completion | ✅ |

### Pendiente / diferido

- SMB, SQL data retriever sync workers · M365 fase 2 (delta query, datasource probe UI, eTag dedup)
- Import/export, auditoría ampliada, API keys programáticas (fase gobierno)
- Bifrost billing UI / agregación desde `/api/usage`

---

## Verificación rápida

```bash
make dev

# Login
curl -s -X POST http://localhost:8080/api/v1/auth/login \
  -H 'Content-Type: application/json' -d '{"email":"root","password":"root"}' -c /tmp/gm.txt

# Dashboard KPIs + actividad
curl -s http://localhost:8080/api/v1/dashboard/stats -b /tmp/gm.txt | jq .
curl -s http://localhost:8080/api/v1/dashboard/activity -b /tmp/gm.txt | jq '.items[:3]'

# Usage por usuario (root id desde /api/v1/users)
curl -s "http://localhost:8080/api/v1/users/{user_id}/usage?limit=10" -b /tmp/gm.txt | jq .

# Usage por LLM
curl -s "http://localhost:8080/api/v1/llm/{llm_id}/usage?limit=10" -b /tmp/gm.txt | jq .

# Knowledge search
curl -s -X POST "http://localhost:8080/api/v1/knowledge/{id}/search" -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"query":"test"}'

# RSS probe
curl -s -X POST http://localhost:8080/api/v1/knowledge/rss-probe -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"feed_url":"https://news.ycombinator.com/rss"}'

# RSS sync manual
curl -s -X POST "http://localhost:8080/api/v1/knowledge/{id}/sync-rss" -b /tmp/gm.txt | jq .

# Git probe (colección git)
curl -s -X POST http://localhost:8080/api/v1/knowledge/git-probe -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"repo_url":"...","branch":"main"}'

# Graph: crear colección (POST /api/v1/knowledge con source_type=graph), luego nodos/aristas
curl -s -X POST "http://localhost:8080/api/v1/knowledge/{id}/graph/nodes" -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"name":"api-gateway","label":"Service"}'
curl -s -X POST "http://localhost:8080/api/v1/knowledge/{id}/graph/traverse" -b /tmp/gm.txt \
  -H 'Content-Type: application/json' -d '{"start":"api-gateway","max_depth":3}'

# Métricas graph
curl -s http://localhost:8080/metrics | grep graph_
```

**Tests:** `make test` (Postgres en `:5432`) · E2E: `make dev` + `make frontend-embed` + `make test-e2e`

---

## Endpoints destacados (referencia)

| Método | Ruta | Notas |
|--------|------|-------|
| GET | `/api/v1/dashboard/stats` | KPIs admin |
| GET | `/api/v1/dashboard/activity` | Recent Activity |
| GET | `/api/v1/llm/{id}/usage` | Actividad por LLM |
| GET | `/api/v1/llm/{id}/references` | Agentes/knowledge enlazados |
| GET | `/api/v1/users/{id}/usage` | Actividad chat por usuario |
| POST | `/api/v1/knowledge/{id}/sync-s3` | Sync S3 |
| POST | `/api/v1/knowledge/{id}/sync-drive` | Sync Drive |
| POST | `/api/v1/knowledge/{id}/sync-git` | Sync Git |
| POST | `/api/v1/knowledge/{id}/sync-web` | Crawl web |
| POST | `/api/v1/knowledge/{id}/sync-rss` | Sync RSS feed |
| POST | `/api/v1/knowledge/git-probe` | Probe repo Git |
| POST | `/api/v1/knowledge/web-probe` | Probe seed URL |
| POST | `/api/v1/knowledge/rss-probe` | Probe RSS feed URL |
| POST | `/api/v1/knowledge/microsoft365-probe` | Probe SharePoint Graph |
| POST | `/api/v1/knowledge/{id}/sync-microsoft365` | Sync SharePoint manual |
| GET/POST | `/api/v1/knowledge/{id}/graph/nodes` | Listar / crear nodos (graph) |
| GET/PUT/DELETE | `/api/v1/knowledge/{id}/graph/nodes/{node_id}` | CRUD nodo |
| GET/POST | `/api/v1/knowledge/{id}/graph/edges` | Listar / crear aristas |
| DELETE | `/api/v1/knowledge/{id}/graph/edges/{edge_id}` | Borrar arista |
| POST | `/api/v1/knowledge/{id}/graph/traverse` | BFS desde nodo (probe/admin) |
| GET | `/api/v1/knowledge/{id}/graph/mutations` | Historial mutaciones async |
| POST | `/api/v1/knowledge/{id}/graph/mutations/{mid}/retry` | Reintentar mutación failed |
| POST | `/api/v1/agents/{id}/run` | Ejecución agente (+ usage en log) |
| POST | `/v1/chat/completions` | OpenAI-compatible (Bearer API key o sesión) |

OpenAPI runtime: http://localhost:8080/openapi.json · Swagger: http://localhost:8080/docs

---

## Documentación relacionada

| Doc | Contenido |
|-----|-----------|
| [`AGENTS.md`](AGENTS.md) | Guía para sesiones AI / convenciones dev |
| [`ARCHITECTURE.md`](ARCHITECTURE.md) | Decisiones de arquitectura |
| [`docs/KNOWLEDGE_SOURCES_PLAN.md`](docs/KNOWLEDGE_SOURCES_PLAN.md) | Roadmap conectores knowledge |
| [`docs/GRAPH_MEMORY_PLAN.md`](docs/GRAPH_MEMORY_PLAN.md) | Graph memory MVP (PG property graph) |
| [`docs/MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md`](docs/MICROSOFT365_KNOWLEDGE_IMPLEMENTATION.md) | SharePoint / M365 sync (Graph API) |
| [`docs/LLM_PROVIDERS_PLAN.md`](docs/LLM_PROVIDERS_PLAN.md) | Proveedores LLM / Bifrost |
| [`docs/OPERATIONS.md`](docs/OPERATIONS.md) | Runbooks, DLQ, métricas |
| [`PARITY_REPORT.md`](PARITY_REPORT.md) | Paridad vs SofIA v1 (informe base 2026-05-12) |
