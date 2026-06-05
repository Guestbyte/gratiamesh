# Estado Actual — GratiaMesh

> Última actualización: **2026-06-05**
> Migraciones Goose: **00024** · Stack: Go 1.25 + Bifrost + PostgreSQL 17 + Tika + SeaweedFS

## TL;DR

- **Stack local:** `make dev` → API `:8080`, UI HMR `:4321`, login `root` / `root`
- **Monolito Go** con UI Astro embebida (`make frontend-embed` antes de probar `:8080` sin HMR)
- **Knowledge:** `files`, `s3`, `drive`, **`git`**, **`web`**, **`rss`**, **`graph`**, **`microsoft365`** (SharePoint Graph; graph = memoria relacional sin Tika)
- **Agentes:** tipos `leaf` / `chain` / `supervisor` / `external` + `orchestration_config` (migración 00017)
- **Usage / tokens:** `gratia.usage_log` alimenta dashboard, acordeones LLM/usuario y métricas chat
- **Observabilidad:** Langfuse OTLP (opt-in) con input/output en trazas chat y agent run
- **Roadmap fuentes:** [`docs/KNOWLEDGE_SOURCES_PLAN.md`](docs/KNOWLEDGE_SOURCES_PLAN.md)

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
- Tokens en filas antiguas pueden seguir en **0** (requests previas al fix SSE); el tráfico nuevo registra counts correctos.

---

## Features por dominio

### Auth y usuarios

| Feature | Estado |
|---------|--------|
| Login JWT + cookie | ✅ |
| CRUD usuarios admin | ✅ |
| API key por usuario + regenerar | ✅ |
| Actividad chat por usuario (usage_log) | ✅ UI + API |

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
| Agent run sync + SSE opcional | ✅ |
| Supervisor / chain / leaf | ✅ |
| Usage tokens en agent runs | ✅ (acumulado por request) |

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
