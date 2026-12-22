# Operations Guide

> GratiaMesh v2 — Monitoring, troubleshooting, and maintenance

## 1. Health checks

```bash
# System health
curl http://localhost:8080/health
# → {"status":"ok","db":"ok"}

# Readiness (DB + extensiones)
curl http://localhost:8080/api/v1/ready
# → {"status":"ready"}

# Version
curl http://localhost:8080/api/v1/version
# → {"version":"2.0.0"}
```

## 1.1 LangSmith tracing (opt-in)

Vars from the LangSmith UI map 1:1:

```bash
LANGSMITH_TRACING=true
LANGSMITH_ENDPOINT=https://api.smith.langchain.com
LANGSMITH_API_KEY=lsv2_pt_…
LANGSMITH_PROJECT=pr-your-project
```

GratiaMesh exports OTLP to `{LANGSMITH_ENDPOINT}/otel/v1/traces`. When LangSmith is enabled it takes priority over Langfuse. Put the API key only in `.env` (gitignored) or Helm `apiConfig.langsmith.apiKey` / Secret — never commit it.

k3s-dev (Helm):

```bash
# From repo root, with key in the environment (not in git):
cd deploy/k3s-dev
helm upgrade --install gratiamesh-dev ./helm/gratiamesh -n gratiamesh -f ./helm/gratiamesh/values-dev.yaml \
  --set apiConfig.langsmith.tracing=true \
  --set apiConfig.langsmith.endpoint=https://api.smith.langchain.com \
  --set apiConfig.langsmith.project=pr-your-project \
  --set apiConfig.langsmith.apiKey="$LANGSMITH_API_KEY"
```

Confirm boot log: `LangSmith OTLP enabled url=… project=…`. Footer `/api/v1/footer/status` shows `health_components.langsmith` when configured. Generate a chat/agent run and check the project in smith.langchain.com.

### Threads (multi-turn grouping)

GratiaMesh sets LangSmith metadata `thread_id` and `session_id` on spans (including children) so the UI **Threads** view groups turns. Mapping:

| Surface | `thread_id` / `session_id` |
|---------|----------------------------|
| Playground / agent `/run` | Chat session UUID |
| `POST /v1/chat/completions` (external) | See client headers/body below |
| Knowledge / datasources / tools / … | HTTP span + `langsmith.metadata.{kind}_id` from the URL |

**External chat clients** — any of:

```http
X-Thread-Id: <stable-id>
X-Session-Id: <stable-id>
X-LangSmith-Thread-Id: <stable-id>
X-Chat-Id: <stable-id>
X-User-Id: <optional-user>
```

Or in the JSON body (OpenAI-compatible extras):

```json
{ "model": "…", "messages": […], "session_id": "…", "thread_id": "…", "user": "…" }
```

Headers win over body. If only `user` is set, it is also used as the sticky thread key (useful for simple SDKs).

Example:

```bash
curl -sk https://gratiamesh.local/v1/chat/completions \
  -H "Authorization: Bearer $TOKEN" \
  -H "Content-Type: application/json" \
  -H "X-Session-Id: demo-thread-1" \
  -d '{"model":"your-llm","messages":[{"role":"user","content":"hola"}]}'
```

After two turns with the same `X-Session-Id`, LangSmith should show one Thread with both runs.

**Do not** set `langsmith.trace.session_id` to a chat UUID — that field is LangSmith’s tracer-session id; a wrong value yields OTLP `404 tracer session not found` and drops the batch.

Noise controls:

- Scheduled ticks (`scheduled_task.*`) are **not** exported unless `GRATIA_TRACE_SCHEDULED_TASKS=true`.
- HTTP middleware skips **GET**/HEAD/OPTIONS (UI polling). Agent/playground `/run` and `/v1/chat/completions` own their root spans.

Agent traces nest: `agent.run` → `Agent:`/`Supervisor:` → `retriever.hybrid` / `tool.*` / `Delegate →` → `bifrost.request` (LLM + token usage).

## 2. Prometheus metrics

### Stack opt-in Prometheus + Grafana

Plan: [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md). Default **off**.

```bash
# From repo root or deploy/k3s-dev:
make observability-up
# → https://grafana.gratiamesh.local (admin / password printed)
# Host: make hosts-add (includes grafana.gratiamesh.local)
make observability-down
```

| Piece | Detail |
|-------|---------|
| Scrape | Bearer `GRATIA_METRICS_SCRAPE_TOKEN` → `GET /metrics` on **api:8080** y **worker:9091** |
| Human auth | Session / `sl_*` with `metrics.view` permission |
| Dashboard | **Official** folder: Overview, **Security & Audit** (uid `gratiamesh-ciso`), FinOps, Education, Data Engineer, Agent (+ PublicOps MCP/sandboxes) |
| Datasource PG | `GratiaMesh PG` → vistas `gratia_metrics.*` (rol RO; migraciones `00082`/`00083`) |
| Alerts | Reglas seed Grafana Unified Alerting (ops UI; no Slack/webhook in MVP). See `deploy/observability/rules/gratiamesh-platform-health.yml` |
| Operate | Grafana button when `GRATIA_GRAFANA_PUBLIC_URL` is set |
| API env (opt-in) | `GRATIA_PROMETHEUS_URL` (cluster DNS) + `GRATIA_GRAFANA_PUBLIC_URL` when `observability.enabled` |

**Fresh install / upgrade (always from the official chart):**

```bash
make observability-sync-dashboards   # regenerates JSON + copies to helm/files (also runs on observability-up)
make observability-up                # Helm + verify ConfigMap keys (6 Official)
```

- Source of truth: `deploy/observability/dashboards/*.json` → Helm `files/observability/dashboards/`.
- Grafana provider Official: `allowUiUpdates: false` (chart JSON overwrites UI).
- `make observability-up` verifies ConfigMap **and** live SQLite (uid/title) against those JSON files; restarts Grafana to re-provision.
- InitContainer `provision-heal`: cleans orphan provisioning, deletes stale folders, and reimports Official (avoids duplicate folders hiding Agent off page 1).
- Provider: `folder: Official` + `folderUid: gratiamesh-official`.
- **Grafana admin password:** Helm `observability.grafana.adminPassword` (required when enabled). Synced on every Grafana pod start (`admin-pass-sync`). Reveal in **Settings → Observability** (`GET /api/v1/admin/observability/grafana`). Reset: change values + `make observability-up`, or `make observability-grafana-reset-password`.
- PG views / role `gratiamesh_grafana`: migraciones Goose (`00082`–`00084`) + Grafana bootstrap initContainer.
- Assistant: `gm_runtime_snapshot` (pool/process/hints) · `gm_prometheus_query` (presets PromQL) · `gm_metrics_overview` (`grafana_url`) — boot via `platformassist.Ensure`

Bring-your-own: `observability.mode=external` + scrape snippet + JSON in `deploy/observability/dashboards/`.

### Available endpoints

| Metric | Type | Description |
|---------|------|-------------|
| `gratia_uptime_seconds` | gauge | Seconds since service start |
| `gratia_memory_alloc_bytes` | gauge | Bytes allocated in Go memory |
| `gratia_goroutines` | gauge | Active goroutines |
| `gratia_http_requests_total` | counter | Total HTTP requests by method, path, status |
| `gratia_http_duration_seconds` | histogram | HTTP request duration |
| `gratia_agent_runs_total` | counter | Total agent runs |
| `gratia_llm_tokens_total` | counter | Tokens consumed per model |
| `gratia_failed_jobs_total` | counter | Failed jobs by kind and error_kind |
| `gratia_data_contract_refused_total` | counter | Agent tool calls refused by a failing data contract (`tool`, `status`) |
| `gratia_chat_messages_total` | counter | Chat messages by role |
| `gratia_agent_channel_events_total` | counter | Agent channel events (`event`=create\|rotate\|delete\|embed_boot, `kind`=api\|web_embed) |
| `gratia_tika_extraction_duration` | histogram | Tika extraction duration |
| `gratia_tika_extraction_errors_total` | counter | Tika extraction errors |
| `gratiamesh_autoscaling_events_total{result=…}` | counter | Autoscaler decisions in **this process** (`applied` / `dry_run` / `blocked`) |
| `gratiamesh_autoscaling_reconcile_events_total` | counter | All events recorded in the process |
| `gratiamesh_autoscaling_events_24h{target_type=…}` | gauge | 24h events per target (from DB; useful on API scrape) |
| `gratiamesh_autoscaling_events_outcome_24h{result=…}` | gauge | 24h events by outcome (from DB) |

> **Internal** extraction (pdfcpu / Office / vision OCR): worker logs (`[IngestKnowledgeDocument]`, `[extraction/ocr]`, `[ReindexKnowledge]`, `[IndexRun]`). Contadores Prometheus `gratia_extraction_ocr_images_total{status=ok|error|skipped}`.
>
> **Scanned PDF (internal):** if digital text is sparse and OCR is on, worker rasterizes pages with **poppler `pdftoppm`** (`poppler-utils` package in worker image). No binary → warning and Tika recommended. Does not use MuPDF/go-fitz.

### Recommended alerts (Prometheus Rules)

Provisioned in Grafana Unified Alerting when enabling observability (`observability-grafana` ConfigMap `rules.yaml`).
Referencia PromQL: [`deploy/observability/rules/gratiamesh-platform-health.yml`](../deploy/observability/rules/gratiamesh-platform-health.yml).

| Alert | Signal | `for` | Severity |
|--------|-------|-------|-----------|
| GratiaMeshHighErrorRate | `sum(rate(gratia_http_requests_total{status=~"5.."}[5m])) > 0.1` | 2m | warning |
| GratiaMeshDLQGrowing | `sum(gratia_failed_jobs_total) > 50` | 10m | warning |
| GratiaMeshMemoryHigh | `max(gratia_memory_alloc_bytes) > 512Mi` | 5m | warning |
| GratiaMeshJobsPendingHigh | `sum(background_jobs_pending) > 50` | 10m | warning |
| GratiaMeshAutoscalerDryRunActive | dry_run events 24h > 0 | 1h | info |
| GratiaMeshAutoscalerApplied | applied events 24h > 5 | 15m | warning |
| GratiaMeshEmbeddingCoverageLow | coverage < 0.85 (with chunks) | 15m | warning |
| GratiaMeshIngestFailSpike | rate failed Ingest/Sync/Reindex | 10m | warning |
| GratiaMeshPostgresSizeHigh | DB > 30Gi | 30m | warning |

**Not in seed:** SpendAnomaly (F8). **External contact points** (Slack/webhook): post-MVP; firings only in Grafana UI. Product SMTP = [`PLAN_ALERTS`](PLAN_ALERTS.md) (separate plane).

```yaml
# High error rate (example; source of truth = Helm / rules/*.yml)
- alert: GratiaMeshHighErrorRate
  expr: sum(rate(gratia_http_requests_total{status=~"5.."}[5m])) > 0.1
  for: 2m
  labels:
    severity: warning

# Failed jobs accumulating
- alert: GratiaMeshDLQGrowing
  expr: sum(gratia_failed_jobs_total) > 50
  for: 10m
  labels:
    severity: warning

# Memory leak suspicion
- alert: GratiaMeshMemoryHigh
  expr: max(gratia_memory_alloc_bytes) > 536870912  # 512MB
  for: 5m
  labels:
    severity: warning

# Autoscaler activity (DB gauges — prefer over process counters on API scrape)
- alert: GratiaMeshAutoscalerDryRunActive
  expr: sum(gratiamesh_autoscaling_events_outcome_24h{result="dry_run"}) > 0
  for: 1h
  labels:
    severity: info

- alert: GratiaMeshAutoscalerApplied
  expr: sum(gratiamesh_autoscaling_events_outcome_24h{result="applied"}) > 5
  for: 15m
  labels:
    severity: warning
```

## 2.1 Internal autoscaler (runbook)

Plan: [`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md). Scales **worker** / **sandbox** / **api** Deployments via `AutoscaleReconcileJob` (default **off + dry_run**).

### Ops checklist (enable safely)

1. Confirm **HPA/KEDA Helm are off** for the same target (mutual exclusion — see [`DEPLOY.md`](DEPLOY.md) §Scaling.
2. Settings → Autoscaling: `enabled=true`, `dry_run=true`, desired targets on.
3. Worker pods have `GRATIA_WORKER_DEPLOYMENT_NAME` / `GRATIA_API_DEPLOYMENT_NAME` y RBAC `deployments` get/update/patch.
4. Observar UI Operate → **Autoscaling** (`/admin/operate/autoscaling`) o API:
   ```bash
   curl -fsSk -b cookies.txt \
     'https://gratiamesh.local/api/v1/admin/autoscaling/events?limit=20'
   ```
5. Prometheus (admin): `gratiamesh_autoscaling_events_total{result="dry_run"}` should increase; `applied` = 0 while `dry_run`.
6. Only then `dry_run=false` in a controlled environment. Kill-switch: `enabled=false`.
7. Pause the kind: Jobs → pause `AutoscaleReconcileJob` (jobcontrol).
8. Retention: `autoscaling_events` is purged using the same `job_retention_days` as the job queue.

### Signals per target

| Target | Primary | Never scale-to-zero |
|--------|----------|---------------------|
| Worker | queue `background_jobs` + pending age | yes (min≥1) |
| Sandbox | invokes/min + p95 (`tool_invocations`); opt-in `config.autoscaling` | no (min=0 opt-in) |
| API | p95/RPS/5xx (`HTTPLoadSampler` → `autoscaling_live_signals`) | yes |

## 3. Failed Jobs (DLQ)

> Failed jobs live in the same queue `background_jobs` (status `failed`).
> UI: **Operate → Jobs** with `Failed` filter (`/admin/operate/jobs?status=failed`).

### Job kind pause / LLM circuit

- List policies: `GET /api/v1/admin/background-jobs/kinds` (`paused`, `paused_by`, `pause_reason`, `max_running`).
- Pause/resume: `PATCH …/kinds/{kind}` `{"paused":true|false}`.
- Parallelism: `PATCH …/kinds/{kind}` `{"max_running":2}` (1–32; `0` = unlimited). Default for Extract/Discover is **2** so they share slots with ingest (default `max_concurrent_jobs=4`) without going fully serial.
- On provider **402/403** (embed/extract), auto-pause Extract + Discover (`paused_by=circuit`). Ingest keeps running. Resume with `paused:false`, then reindex for embeddings.
- Storm guard is the **pending ceiling** (~200 extract jobs), not `max_running`. Backlog fills the same kind when slots free.
- Metric: `job_kind_circuit_trips_total`.

### View failed jobs

```bash
# List all
curl "http://localhost:8080/api/v1/admin/background-jobs?status=failed" \
  -H "Authorization: Bearer $JWT"

# Filter by kind
curl "http://localhost:8080/api/v1/admin/background-jobs?status=failed&kind=IngestKnowledgeJob" \
  -H "Authorization: Bearer $JWT"

# Job detail
curl http://localhost:8080/api/v1/admin/background-jobs/$ID \
  -H "Authorization: Bearer $JWT"
```

### Retry a job

```bash
curl -X POST http://localhost:8080/api/v1/admin/background-jobs/$ID/retry \
  -H "Authorization: Bearer $JWT"
```

### Discard a job

```bash
curl -X DELETE http://localhost:8080/api/v1/admin/background-jobs/$ID \
  -H "Authorization: Bearer $JWT"
```

### Error classification (error_kind / DLQ)

The internal table `gratia.failed_jobs` (fed by runner DLQ middleware)
records exhausted jobs for alerts/webhooks; operations use
`background_jobs` with the endpoints above.

| `error_kind` | Meaning | Recommended action |
|--------------|-------------|-------------------|
| `transient` | Transient error (timeout, 5xx) | Retry immediately |
| `permanent_429` | LLM provider rate limit | Wait + retry |
| `permanent_400` | Invalid request | Discard, review payload |
| `permanent_unsupported` | Unsupported file format | Discard |
| `permanent_corrupted` | Corrupt file | Discard |

## 4. Agent troubleshooting

### Agent returns 403 (Kill Switch)

```bash
# Check if agent is disabled
curl http://localhost:8080/api/v1/agents/$ID \
  -H "Authorization: Bearer $JWT"
# If "enabled": false → PATCH to true

curl -X PATCH "http://localhost:8080/api/v1/agents/$ID/enabled" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $JWT" \
  -d '{"enabled":true}'
```

### Agent halt and binding health

`GET /api/v1/agents/$ID/binding-health` lists halt state, disabled (dead) tools, untyped MCP tools and bound data-product contracts with their `consumption_policy`. Halt/resume is `PATCH …/enabled` (audit actions `halt` / `resume`). A data product with `consumption_policy=refuse` and `validation_status=failed` makes its catalog/record tools return `data_contract_failed` (`gratia_data_contract_refused_total`).

### Agent does not respond (timeout)

1. Verify upstream concurrency: `SELECT max_concurrent_upstream FROM gratia.app_settings;`
2. Check connection a Bifrost: `curl http://localhost:8080/health`
3. Review metrics: `gratia_llm_tokens_total` + `gratia_agent_runs_total`
4. If there are LLM provider 429s: raise `max_concurrent_upstream` or wait for rate limit

### Context too long / agent “forgets” recent context

Ver [`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md).

1. **Window:** `chat_memory_limit` on agent detail (default 20). The runtime loads the **last N** messages, not the oldest.
2. **Policy:** columna `context_policy` (JSON) — tool result truncation, prune between rounds, extractive summary if `summarize_when_messages_gt`, cap RAG (`max_rag_chars`), Tool RAG (`tool_retrieval`).
3. **Manual compact:** tool `gm_compact_session` (`sessions.compact`, admin + `confirm=true`) or chat with `gratia-assistant`.
4. **Assistant seed:** `gratia-assistant` has `tool_retrieval=semantic` + fixed core; review with `GET /api/v1/agents` → `contextPolicy`.
5. **Tool RAG (large catalogs):** not all tools injected into the prompt.
   - Ranking: embeddings (`gratia.tool_embeddings`) if there is LLM `type=embeddings` reachable; else → keyword (+ aliases ES→EN).
   - Cold start: embeds up to 32 tools/request (backlog on following turns); failures logged `[tool_rag]`.
   - `tool_retrieval=off` with **>40** effective tools → soft-upgrade a `semantic` (avoids dumping on the model).
   - Cap activo post-expand ≥ core+top_k (default 48 / dynamic headroom) so `gm_discover_tools` / recovery keep injecting.
   - Invocaciones `platform` (`gm_*`) also go to `tool_invocations` (like MCP).

```bash
# View assistant policy
curl -fsSk https://gratiamesh.local/api/v1/agents \
  -H "Authorization: Bearer $JWT" \
  | jq '.[] | select(.indicator=="gratia-assistant") | {chatMemoryLimit, contextPolicy}'

# Tool embeddings (0 = keyword ranking only)
# SELECT count(*), embedding_model FROM gratia.tool_embeddings GROUP BY 2;
```

## 5. Knowledge troubleshooting

### Upload does not process

```bash
# Check knowledge status
curl http://localhost:8080/api/v1/knowledge \
  -H "Authorization: Bearer $JWT"

# If status = "error", see detail
curl http://localhost:8080/api/v1/knowledge/$ID \
  -H "Authorization: Bearer $JWT"
# Review "error_count" and "last_error"
```

### Reindex a knowledge collection

```bash
# Enqueues ReindexKnowledgeJob (202 Accepted); does not block API
curl -X POST "http://localhost:8080/api/v1/knowledge/$ID/reindex" \
  -H "Authorization: Bearer $JWT"
```

Deleting a document (`DELETE …/documents/{docId}`) also enqueues that reindex on the worker.

### RSS sync

```bash
# Enqueues SyncKnowledgeRSSJob (202); worker fetches + ingests
curl -X POST "http://localhost:8080/api/v1/knowledge/$ID/sync-rss" \
  -H "Authorization: Bearer $JWT"
```

RSS collections with `sync_schedule` non-empty enter the schedule tick (60s), same as S3/Drive/Git/Web/M365.

### Tika does not respond

```bash
# k3s-dev
kubectl get pods -n gratiamesh -l app.kubernetes.io/component=tika
kubectl logs -n gratiamesh -l app.kubernetes.io/component=tika --tail=80
# Probe HTTP (port-forward if needed)
kubectl -n gratiamesh port-forward svc/gratiamesh-dev-tika 9998:9998
curl -fsS http://127.0.0.1:9998/version
```

If the chart has `tika.enabled=false`, the pod does not exist: **expected**. Then Settings must use mode `internal` (see next runbook).

### Extraction checklist “Tika optional” / internal-only

Before `helm … --set tika.enabled=false` (detail in [`DEPLOY.md`](DEPLOY.md) § Tika optional):

1. **Capabilities (admin):**  
   `GET /api/v1/app-settings/extraction-capabilities` → anotar `global_mode`, `ocr_ready`, `tika_state`, `auto_internal_content_types`.
2. **Default DB (global):** `app_settings.extraction_mode = 'internal'` (Settings UI → Save extraction).  
   Knowledges nuevos file-like defaultean a `auto` (router MIME); force global `internal` only if you want to disable Tika on `inherit` overrides.
3. **Overrides:** no critical knowledge on `extraction_mode='tika'` (or accept they will fail after turning off the sidecar).  
   With `auto`: internal MIME (digital PDF, Office OOXML, text/CSV/MD/HTML) still without Tika; `.doc`/OCR image/legacy remain `skipped` (no DLQ) if Tika is off.
4. **Smoke ingest (worker):** upload digital PDF + DOCX + (optional) PNG with OCR; jobs `IngestKnowledgeDocumentJob` → `completed`; docs `ready` (or `skipped` for legacy if Tika off).
5. **DLQ / errores:** no recent errors `tika unavailable` / `TIKA_BASE_URL unset` in `background_jobs` / DLQ. Docs `skipped` are expected with `auto` + Tika off.
6. **Agent:** RAG question over corpus; badge 📚 if applicable (score vectorial).

Rollback: `--set tika.enabled=true` + wait `/version` OK. Re-ingest docs `skipped` via Retry in UI.

## 6. Maintenance

### DB pool (`pgxpool`) and dedicated sessions

Vars (defaults in `gratia-backend/internal/db/connect.go`):

| Env | Default | Notes |
|-----|---------|--------|
| `GRATIA_DB_POOL_MAX_CONNS` | `NumCPU * 4` | Per process (api and worker each have their own pool) |
| `GRATIA_DB_POOL_MIN_CONNS` | `2` | Warm floor |
| `GRATIA_DB_POOL_MAX_CONN_LIFETIME` | `30m` | + 20% jitter |
| `GRATIA_DB_POOL_MAX_CONN_IDLE` | `5m` | |
| `GRATIA_DB_POOL_HEALTHCHECK` | `30s` | |

**Budget** (all clients sharing one Postgres):

```text
api_replicas × MAX_CONNS
  + worker_replicas × MAX_CONNS
  + worker_replicas × 1          # dedicated LISTEN conn (outside pool)
  + concurrent_reindexes × 1     # dedicated advisory-lock conn while reindex/embed runs
  + Bifrost max_open_conns
  + admin / migrations headroom
  ≤ max_connections
```

Chat / `/v1/responses` / agent run do **not** hold a pool connection during Bifrost/SSE. Knowledge reindex keeps an advisory lock on a **dedicated** session (not a pool slot) for the whole rebuild+embed so `gratia_dbpool_acquired_conns` must not stick near max for minutes during reindex.

Watch Prometheus: `gratia_dbpool_empty_acquire_total`, `gratia_dbpool_acquire_seconds_total`, `gratia_dbpool_acquired_conns`.

PgBouncer (if introduced): **session** mode required — LISTEN and advisory locks are session-scoped. See [`PGBOUNCER_PRODUCTION_K8S.md`](PGBOUNCER_PRODUCTION_K8S.md).

### PostgreSQL 18 — async I/O (fase B)

El chart k3s-dev fija `postgres.ioMethod: worker` → contenedor `postgres -c io_method=worker` ([`PLAN_POSTGRES_18.md`](PLAN_POSTGRES_18.md)).

- **`worker`** — default portable (dev/prod chart).
- **`io_uring`** — bare metal / recent kernel only; set `postgres.ioMethod` in Helm values or Compose args.
- **`sync`** — pre-18 behavior (diagnostic rollback).

Comprobar en caliente:

```sql
SHOW io_method;
```

Useful measurement after change: `VACUUM ANALYZE gratia.background_jobs;` / `gratia.knowledge_chunks;` + `EXPLAIN (ANALYZE, BUFFERS)` of job claim and hybrid search.

### Purge old chat messages

```sql
-- Run manually in PostgreSQL
DELETE FROM gratia.chat_messages
WHERE created_at < now() - interval '90 days';

VACUUM ANALYZE gratia.chat_messages;
```

### Update embedding model

```sql
-- Change target model
UPDATE gratia.app_settings
SET pending_embedding_model = 'voyage/voyage-3/1024',
    current_embedding_model = 'openai/text-embedding-3-small/1536';
```

This triggers `ReindexEmbeddingsJob` que regenera embeddings in background.

### JWT secret rotation

1. Change `JWT_SECRET` in environment variables
2. Restart container
3. All users must log in again
4. Cookies antiguas will be invalid

## 7. Logs

```bash
# GratiaMesh
docker logs v2-gratiamesh-1 --tail 200

# Filter errors
docker logs v2-gratiamesh-1 2>&1 | grep -E "error|ERROR|panic|fatal"

# Bifrost
docker logs v2-bifrost-1 --tail 100

# PostgreSQL
docker logs v2-gratia-db-1 --tail 100
```

## 8. Usage log and tokens (chat)

The dashboard (`chat_tokens_24h`, Recent Activity) and the accordions in **Edit LLM** / **Edit user** read `gratia.usage_log`.

```bash
# Per-user summary (last 24 h)
docker compose -f docker-compose.yml exec -T gratia-db psql -U gratia -d gratia -c "
  SELECT u.email, COUNT(*) AS requests,
         SUM(ul.tokens_in + ul.tokens_out) AS tokens
  FROM gratia.usage_log ul
  JOIN gratia.users u ON u.id = ul.user_id
  WHERE ul.operation = 'chat' AND ul.created_at > now() - interval '24 hours'
  GROUP BY u.email ORDER BY tokens DESC;
"

# API (admin session)
curl -s "http://localhost:8080/api/v1/users/{user_id}/usage?limit=20" -b /tmp/gm.txt | jq .
curl -s "http://localhost:8080/api/v1/llm/{llm_id}/usage?limit=20" -b /tmp/gm.txt | jq .
```

| Symptom | Usual cause |
|---------|----------------|
| KPI tokens = 0 with active chat | Old requests with `stream: true` before the SSE fix; or backend not rebuilt (`make sqlc-generate` + Air restart) |
| Empty user accordion / 404 | Ruta `/api/v1/users/{id}/usage` not deployed — revisar logs `gratiamesh` y rebuild |
| Agent runs without tokens | Verify version includes `llmgateway/usage_ctx.go` (accumulator in `POST /agents/{id}/run`) |

Fuentes en `usage_log.source`: `raw` (API/playground), `session` (chat UI), `agent` (agent run).

### AI-Lite / no-LLM shortcut

> Context (2026-08): inference cost **does not scale linearly** with superficial task complexity (cf. analysis *From Tokenmaxxing to Token Rationing*, [TODO.md](../PUBLIC_ROADMAP.md)). By default, **do not send to upstream LLM** what has a deterministic route.

**Patterns to route to script/parser before LLM:**

| Task | AI-Lite route | Why |
|------|---------------|-----|
| PDF → PPT / extract visual structure | LibreOffice / `pdfcpu` / Tika | hundreds of thousands of tokens if the LLM must reconstruct layout |
| Format conversion (markdown, html, json, csv) | `pandoc`, scripts Go | deterministic regex/parser |
| Tabular OCR / invoices | Tesseract or dedicated vision; **no** LLM vision unless reasoning needed | Tesseract ≥95% on structured tables, $0 tokens |
| Executive summary of single doc ≤ 4k words | extractive script + heuristic | no complex reasoning, no model |
| Field normalization (dates, amounts, tax IDs) | regex + validator | deterministic |
| "Find section X" in repo docs | `rg` / grep | classic RAG is overkill |
| Closed 1-N classification | lightweight classifier (logistic/SVM) or tiny LLM | frontier LLM for {spam/no-spam} is wasted spend |

**How to apply in GratiaMesh:**

- Roadmap #1 (Tools): add `tool_type=no_op` or **routing policy** in `BuildToolset` so that, before choosing an upstream LLM, it checks for a deterministic tool (extractor/parser) covering the same intent.
- `OPERATIONS.md` § 1.1 / LangSmith already has visibility into Bifrost spans; add, when implemented, span `tool.noop` for avoided-cost audit.
- `app_settings.cost_alerts_enabled` (placeholder for #14 Prom/Grafana) → enable *consumption anomaly* alerts (actual vs baseline consumption for the task; e.g. PDF→PPT > 5× baseline → alert).

**Anti-pattern:** offering "PDF → PPT" as flagship use case. This is the example Accenture cites as *token black hole* without real reasoning.

## 9. HTTP rate limit

Anonymous callers: `app_settings.rate_limit_per_minute` (default 250) per client IP and path. A valid session or API key: per user, `max(4 × that value, 1000)` per minute. Health, docs, and `/_astro` are exempt. Response is 429 with `Retry-After: 60`.

`GRATIA_RATE_LIMIT_ENABLED=false` disables the limiter even if Settings has it on. Compose defaults to `false`. The public VPS deploy sets `true`. Counter: `gratia_http_rate_limited_total`. Trust model and customer wording: [`INFORME_DEFENSA_TECNICA.md`](INFORME_DEFENSA_TECNICA.md).

CLI: `gratiamesh api GET /api/v1/app-settings` (admin). There is no separate `get` shortcut.

## 10. Emergency commands

```bash
# Stop everything
make dev-down

# Delete PostgreSQL volume and restart from scratch
docker volume rm v2_gratia_pgdata
make dev

# Rebuild image from scratch
docker compose -f docker-compose.yml down
docker image rm v2-gratiamesh
make dev
```