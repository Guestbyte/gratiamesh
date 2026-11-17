# Guía de Operación

> GratiaMesh v2 — Monitoreo, Troubleshooting y Mantenimiento

## 1. Verificación de Estado

```bash
# Health del sistema
curl http://localhost:8080/health
# → {"status":"ok","db":"ok"}

# Readiness (DB + extensiones)
curl http://localhost:8080/api/v1/ready
# → {"status":"ready"}

# Versión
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

## 2. Métricas Prometheus

### Stack opt-in Prometheus + Grafana

Plan: [`PLAN_PROMETHEUS_GRAFANA.md`](PLAN_PROMETHEUS_GRAFANA.md). Default **off**.

```bash
# From repo root or deploy/k3s-dev:
make observability-up
# → https://grafana.gratiamesh.local (admin / password printed)
# Host: make hosts-add (incluye grafana.gratiamesh.local)
make observability-down
```

| Pieza | Detalle |
|-------|---------|
| Scrape | Bearer `GRATIA_METRICS_SCRAPE_TOKEN` → `GET /metrics` en **api:8080** y **worker:9091** |
| Auth humana | Sesión / `sl_*` con permiso `metrics.view` |
| Dashboard | Carpeta **Official**: Overview, **Security & Audit** (uid `gratiamesh-ciso`), FinOps, Education, Data Engineer, Agent (+ PublicOps MCP/sandboxes) |
| Datasource PG | `GratiaMesh PG` → vistas `gratia_metrics.*` (rol RO; migraciones `00082`/`00083`) |
| Alertas | Reglas seed Grafana Unified Alerting (ops UI; sin Slack/webhook en MVP). Ver `deploy/observability/rules/gratiamesh-platform-health.yml` |
| Operate | Botón Grafana si `GRATIA_GRAFANA_PUBLIC_URL` está set |
| API env (opt-in) | `GRATIA_PROMETHEUS_URL` (cluster DNS) + `GRATIA_GRAFANA_PUBLIC_URL` cuando `observability.enabled` |

**Fresh install / upgrade (Official siempre desde chart):**

```bash
make observability-sync-dashboards   # regenera JSON + copia a helm/files (también lo hace observability-up)
make observability-up                # Helm + verify ConfigMap keys (6 Official)
```

- Fuente de verdad: `deploy/observability/dashboards/*.json` → Helm `files/observability/dashboards/`.
- Grafana provider Official: `allowUiUpdates: false` (el JSON del chart pisa UI).
- `make observability-up` verifica ConfigMap **y** SQLite live (uid/title) contra esos JSON; reinicia Grafana para re-provisionar.
- InitContainer `provision-heal`: limpia provisioning huérfano, borra carpetas viejas y reimporta Official (evita carpetas duplicadas que esconden Agent fuera de la 1ª página).
- Provider: `folder: Official` + `folderUid: gratiamesh-official`.
- **Grafana admin password:** Helm `observability.grafana.adminPassword` (required when enabled). Synced on every Grafana pod start (`admin-pass-sync`). Reveal in **Settings → Observability** (`GET /api/v1/admin/observability/grafana`). Reset: change values + `make observability-up`, or `make observability-grafana-reset-password`.
- Vistas PG / rol `gratiamesh_grafana`: migraciones Goose (`00082`–`00084`) + bootstrap initContainer de Grafana.
- Assistant: `gm_runtime_snapshot` (pool/process/hints) · `gm_prometheus_query` (presets PromQL) · `gm_metrics_overview` (`grafana_url`) — boot via `platformassist.Ensure`

Bring-your-own: `observability.mode=external` + snippet de scrape + JSON en `deploy/observability/dashboards/`.

### Endpoints Disponibles

| Métrica | Tipo | Descripción |
|---------|------|-------------|
| `gratia_uptime_seconds` | gauge | Segundos desde el inicio del servicio |
| `gratia_memory_alloc_bytes` | gauge | Bytes allocados en memoria Go |
| `gratia_goroutines` | gauge | Goroutines activas |
| `gratia_http_requests_total` | counter | Total de requests HTTP por método, path, status |
| `gratia_http_duration_seconds` | histogram | Duración de requests HTTP |
| `gratia_agent_runs_total` | counter | Total de ejecuciones de agentes |
| `gratia_llm_tokens_total` | counter | Tokens consumidos por modelo |
| `gratia_failed_jobs_total` | counter | Jobs fallados por tipo y error_kind |
| `gratia_chat_messages_total` | counter | Mensajes de chat por role |
| `gratia_agent_channel_events_total` | counter | Eventos de canales agente (`event`=create\|rotate\|delete\|embed_boot, `kind`=api\|web_embed) |
| `gratia_tika_extraction_duration` | histogram | Duración de extracción Tika |
| `gratia_tika_extraction_errors_total` | counter | Errores de extracción Tika |
| `gratiamesh_autoscaling_events_total{result=…}` | counter | Decisiones del autoscaler en **este proceso** (`applied` / `dry_run` / `blocked`) |
| `gratiamesh_autoscaling_reconcile_events_total` | counter | Todos los eventos registrados en el proceso |
| `gratiamesh_autoscaling_events_24h{target_type=…}` | gauge | Eventos 24h por target (desde DB; útil en scrape API) |
| `gratiamesh_autoscaling_events_outcome_24h{result=…}` | gauge | Eventos 24h por outcome (desde DB) |

> Extracción **internal** (pdfcpu / Office / vision OCR): logs del worker (`[IngestKnowledgeDocument]`, `[extraction/ocr]`, `[ReindexKnowledge]`, `[IndexRun]`). Contadores Prometheus `gratia_extraction_ocr_images_total{status=ok|error|skipped}`.
>
> **PDF escaneado (internal):** si el texto digital es escaso y OCR está on, el worker rasteriza páginas con **poppler `pdftoppm`** (paquete `poppler-utils` en imagen worker). Sin binario → warning y se recomienda Tika. No usa MuPDF/go-fitz.

### Alertas Recomendadas (Prometheus Rules)

Provisionadas en Grafana Unified Alerting al activar observability (`observability-grafana` ConfigMap `rules.yaml`).
Referencia PromQL: [`deploy/observability/rules/gratiamesh-platform-health.yml`](../deploy/observability/rules/gratiamesh-platform-health.yml).

| Alerta | Señal | `for` | Severidad |
|--------|-------|-------|-----------|
| GratiaMeshHighErrorRate | `sum(rate(gratia_http_requests_total{status=~"5.."}[5m])) > 0.1` | 2m | warning |
| GratiaMeshDLQGrowing | `sum(gratia_failed_jobs_total) > 50` | 10m | warning |
| GratiaMeshMemoryHigh | `max(gratia_memory_alloc_bytes) > 512Mi` | 5m | warning |
| GratiaMeshJobsPendingHigh | `sum(background_jobs_pending) > 50` | 10m | warning |
| GratiaMeshAutoscalerDryRunActive | dry_run events 24h > 0 | 1h | info |
| GratiaMeshAutoscalerApplied | applied events 24h > 5 | 15m | warning |
| GratiaMeshEmbeddingCoverageLow | coverage < 0.85 (con chunks) | 15m | warning |
| GratiaMeshIngestFailSpike | rate failed Ingest/Sync/Reindex | 10m | warning |
| GratiaMeshPostgresSizeHigh | DB > 30Gi | 30m | warning |

**No en seed:** SpendAnomaly (F8). **Contact points externos** (Slack/webhook): post-MVP; firings solo en Grafana UI. Producto SMTP = [`PLAN_ALERTS`](PLAN_ALERTS.md) (plano distinto).

```yaml
# High error rate (ejemplo; fuente de verdad = Helm / rules/*.yml)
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

## 2.1 Autoscaler interno (runbook)

Plan: [`PLAN_INTERNAL_AUTOSCALER.md`](PLAN_INTERNAL_AUTOSCALER.md). Escala Deployments **worker** / **sandbox** / **api** vía job `AutoscaleReconcileJob` (default **off + dry_run**).

### Checklist ops (activar con seguridad)

1. Confirmar que **HPA/KEDA Helm están off** para el mismo target (exclusión mutua — ver [`DEPLOY.md`](DEPLOY.md) §Escalado).
2. Settings → Autoscaling: `enabled=true`, `dry_run=true`, targets deseados on.
3. Worker pods tienen `GRATIA_WORKER_DEPLOYMENT_NAME` / `GRATIA_API_DEPLOYMENT_NAME` y RBAC `deployments` get/update/patch.
4. Observar UI Operate → **Autoscaling** (`/admin/operate/autoscaling`) o API:
   ```bash
   curl -fsSk -b cookies.txt \
     'https://gratiamesh.local/api/v1/admin/autoscaling/events?limit=20'
   ```
5. Prometheus (admin): `gratiamesh_autoscaling_events_total{result="dry_run"}` debe subir; `applied` = 0 mientras `dry_run`.
6. Solo entonces `dry_run=false` en un entorno controlado. Kill-switch: `enabled=false`.
7. Pausar el kind: Jobs → pause `AutoscaleReconcileJob` (jobcontrol).
8. Retención: `autoscaling_events` se purgan con el mismo `job_retention_days` que la cola.

### Señales por target

| Target | Primaria | Nunca scale-to-zero |
|--------|----------|---------------------|
| Worker | cola `background_jobs` + edad pending | sí (min≥1) |
| Sandbox | invokes/min + p95 (`tool_invocations`); opt-in `config.autoscaling` | no (min=0 opt-in) |
| API | p95/RPS/5xx (`HTTPLoadSampler` → `autoscaling_live_signals`) | sí |

## 3. Failed Jobs (DLQ)

> Los jobs fallidos viven en la misma cola `background_jobs` (estado `failed`).
> UI: **Operate → Jobs** con filtro `Failed` (`/admin/operate/jobs?status=failed`).

### Ver Jobs Fallados

```bash
# Listar todos
curl "http://localhost:8080/api/v1/admin/background-jobs?status=failed" \
  -H "Authorization: Bearer $JWT"

# Filtrar por tipo
curl "http://localhost:8080/api/v1/admin/background-jobs?status=failed&kind=IngestKnowledgeJob" \
  -H "Authorization: Bearer $JWT"

# Detalle de un job
curl http://localhost:8080/api/v1/admin/background-jobs/$ID \
  -H "Authorization: Bearer $JWT"
```

### Reintentar un Job

```bash
curl -X POST http://localhost:8080/api/v1/admin/background-jobs/$ID/retry \
  -H "Authorization: Bearer $JWT"
```

### Descartar un Job

```bash
curl -X DELETE http://localhost:8080/api/v1/admin/background-jobs/$ID \
  -H "Authorization: Bearer $JWT"
```

### Clasificación de Errores (error_kind / DLQ)

La tabla interna `gratia.failed_jobs` (alimentada por el DLQ middleware del runner)
registro los jobs agotados para alertas/webhooks; la operación se hace sobre
`background_jobs` con los endpoints anteriores.

| `error_kind` | Significado | Acción Recomendada |
|--------------|-------------|-------------------|
| `transient` | Error temporal (timeout, 5xx) | Reintentar inmediatamente |
| `permanent_429` | Rate limit del proveedor LLM | Esperar + reintentar |
| `permanent_400` | Solicitud inválida | Descartar, revisar payload |
| `permanent_unsupported` | Formato de archivo no soportado | Descartar |
| `permanent_corrupted` | Archivo corrupto | Descartar |

## 4. Troubleshooting de Agentes

### Agente devuelve 403 (Kill Switch)

```bash
# Verificar si el agente está deshabilitado
curl http://localhost:8080/api/v1/agents/$ID \
  -H "Authorization: Bearer $JWT"
# Si "enabled": false → PATCH a true

curl -X PATCH "http://localhost:8080/api/v1/agents/$ID/enabled" \
  -H "Content-Type: application/json" \
  -H "Authorization: Bearer $JWT" \
  -d '{"enabled":true}'
```

### Agente no responde (timeout)

1. Verificar concurrencia upstream: `SELECT max_concurrent_upstream FROM gratia.app_settings;`
2. Verificar conexión a Bifrost: `curl http://localhost:8080/health`
3. Revisar métricas: `gratia_llm_tokens_total` + `gratia_agent_runs_total`
4. Si hay 429s del proveedor LLM: aumentar `max_concurrent_upstream` o esperar rate limit

### Contexto muy largo / agente “olvida” lo reciente

Ver [`PLAN_CONTEXT_POLICY.md`](PLAN_CONTEXT_POLICY.md).

1. **Ventana:** `chat_memory_limit` en ficha agente (default 20). El runtime carga los **últimos N** mensajes, no los más antiguos.
2. **Policy:** columna `context_policy` (JSON) — truncado de tool results, prune entre rounds, summary extractivo si `summarize_when_messages_gt`, cap RAG (`max_rag_chars`), Tool RAG (`tool_retrieval`).
3. **Compact manual:** tool `gm_compact_session` (`sessions.compact`, admin + `confirm=true`) o chat con `gratia-assistant`.
4. **Assistant seed:** `gratia-assistant` trae `tool_retrieval=semantic` + core fijo; revisar con `GET /api/v1/agents` → `contextPolicy`.
5. **Tool RAG (catálogos grandes):** no se inyectan todas las tools en el prompt.
   - Ranking: embeddings (`gratia.tool_embeddings`) si hay LLM `type=embeddings` reachable; si no → keyword (+ aliases ES→EN).
   - Cold start: se embebe hasta 32 tools/request (backlog en turns siguientes); fallos se loguean `[tool_rag]`.
   - `tool_retrieval=off` con **>40** tools effective → soft-upgrade a `semantic` (evita dump al modelo).
   - Cap activo post-expand ≥ core+top_k (default 48 / headroom dinámico) para que `gm_discover_tools` / recovery sigan inyectando.
   - Invocaciones `platform` (`gm_*`) también van a `tool_invocations` (como MCP).

```bash
# Ver policy del assistant
curl -fsSk https://gratiamesh.local/api/v1/agents \
  -H "Authorization: Bearer $JWT" \
  | jq '.[] | select(.indicator=="gratia-assistant") | {chatMemoryLimit, contextPolicy}'

# Embeddings de tools (0 = solo keyword ranking)
# SELECT count(*), embedding_model FROM gratia.tool_embeddings GROUP BY 2;
```

## 5. Troubleshooting de Knowledge

### Upload no procesa

```bash
# Verificar estado del knowledge
curl http://localhost:8080/api/v1/knowledge \
  -H "Authorization: Bearer $JWT"

# Si status = "error", ver detalle
curl http://localhost:8080/api/v1/knowledge/$ID \
  -H "Authorization: Bearer $JWT"
# Revisar "error_count" y "last_error"
```

### Reindexar un Knowledge

```bash
# Encola ReindexKnowledgeJob (202 Accepted); no bloquea el API
curl -X POST "http://localhost:8080/api/v1/knowledge/$ID/reindex" \
  -H "Authorization: Bearer $JWT"
```

Borrar un documento (`DELETE …/documents/{docId}`) también encola ese reindex en el worker.

### Sync RSS

```bash
# Encola SyncKnowledgeRSSJob (202); el worker hace fetch + ingest
curl -X POST "http://localhost:8080/api/v1/knowledge/$ID/sync-rss" \
  -H "Authorization: Bearer $JWT"
```

Colecciones RSS con `sync_schedule` distinto de vacío entran en el tick de schedule (60s), igual que S3/Drive/Git/Web/M365.

### Tika no responde

```bash
# k3s-dev
kubectl get pods -n gratiamesh -l app.kubernetes.io/component=tika
kubectl logs -n gratiamesh -l app.kubernetes.io/component=tika --tail=80
# Probe HTTP (port-forward si hace falta)
kubectl -n gratiamesh port-forward svc/gratiamesh-dev-tika 9998:9998
curl -fsS http://127.0.0.1:9998/version
```

Si el chart tiene `tika.enabled=false`, el pod no existe: es **esperado**. Entonces Settings debe usar mode `internal` (ver runbook siguiente).

### Extracción: checklist “Tika opcional” / internal-only

Antes de `helm … --set tika.enabled=false` (detalle en [`DEPLOY.md`](DEPLOY.md) § Tika opcional):

1. **Capabilities (admin):**  
   `GET /api/v1/app-settings/extraction-capabilities` → anotar `global_mode`, `ocr_ready`, `tika_state`, `auto_internal_content_types`.
2. **Default DB (global):** `app_settings.extraction_mode = 'internal'` (Settings UI → Save extraction).  
   Knowledges nuevos file-like defaultean a `auto` (router MIME); forzar `internal` global solo si quieres apagar Tika en overrides `inherit`.
3. **Overrides:** ningún knowledge crítico en `extraction_mode='tika'` (o aceptar que fallarán tras apagar sidecar).  
   Con `auto`: MIME internos (PDF digital, Office OOXML, texto/CSV/MD/HTML) siguen sin Tika; `.doc`/imágenes OCR/legacy quedan `skipped` (no DLQ) si Tika está off.
4. **Smoke ingest (worker):** subir PDF digital + DOCX + (opcional) PNG con OCR; jobs `IngestKnowledgeDocumentJob` → `completed`; docs `ready` (o `skipped` para legacy si Tika off).
5. **DLQ / errores:** sin errores recientes `tika unavailable` / `TIKA_BASE_URL unset` en `background_jobs` / DLQ. Docs `skipped` son esperables con `auto` + Tika off.
6. **Agente:** pregunta RAG que use el corpus; badge 📚 si aplica (score vectorial).

Revertir: `--set tika.enabled=true` + esperar `/version` OK. Re-ingest docs `skipped` vía Retry en UI.

## 6. Mantenimiento

### DB pool (`pgxpool`) y sesiones dedicadas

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
- **`io_uring`** — solo bare metal / kernel reciente; cambiar `postgres.ioMethod` en values o args compose.
- **`sync`** — comportamiento pre-18 (rollback de diagnóstico).

Comprobar en caliente:

```sql
SHOW io_method;
```

Medición útil tras cambiar: `VACUUM ANALYZE gratia.background_jobs;` / `gratia.knowledge_chunks;` + `EXPLAIN (ANALYZE, BUFFERS)` del claim de jobs y del hybrid search.

### Purge de Chat Messages Antiguas

```sql
-- Ejecutar manualmente en PostgreSQL
DELETE FROM gratia.chat_messages
WHERE created_at < now() - interval '90 days';

VACUUM ANALYZE gratia.chat_messages;
```

### Actualizar Modelo de Embeddings

```sql
-- Cambiar modelo objetivo
UPDATE gratia.app_settings
SET pending_embedding_model = 'voyage/voyage-3/1024',
    current_embedding_model = 'openai/text-embedding-3-small/1536';
```

Esto activa el `ReindexEmbeddingsJob` que regenera embeddings en background.

### Rotación de JWT Secret

1. Cambiar `JWT_SECRET` en variables de entorno
2. Reiniciar contenedor
3. Todos los usuarios deben volver a hacer login
4. Cookies antiguas serán inválidas

## 7. Logs

```bash
# GratiaMesh
docker logs v2-gratiamesh-1 --tail 200

# Filtrar errores
docker logs v2-gratiamesh-1 2>&1 | grep -E "error|ERROR|panic|fatal"

# Bifrost
docker logs v2-bifrost-1 --tail 100

# PostgreSQL
docker logs v2-gratia-db-1 --tail 100
```

## 8. Usage log y tokens (chat)

El dashboard (`chat_tokens_24h`, Recent Activity) y los acordeones en **Editar LLM** / **Editar usuario** leen `gratia.usage_log`.

```bash
# Resumen por usuario (últimas 24 h)
docker compose -f docker-compose.yml exec -T gratia-db psql -U gratia -d gratia -c "
  SELECT u.email, COUNT(*) AS requests,
         SUM(ul.tokens_in + ul.tokens_out) AS tokens
  FROM gratia.usage_log ul
  JOIN gratia.users u ON u.id = ul.user_id
  WHERE ul.operation = 'chat' AND ul.created_at > now() - interval '24 hours'
  GROUP BY u.email ORDER BY tokens DESC;
"

# API (sesión admin)
curl -s "http://localhost:8080/api/v1/users/{user_id}/usage?limit=20" -b /tmp/gm.txt | jq .
curl -s "http://localhost:8080/api/v1/llm/{llm_id}/usage?limit=20" -b /tmp/gm.txt | jq .
```

| Síntoma | Causa habitual |
|---------|----------------|
| KPI tokens = 0 con chat activo | Requests antiguas con `stream: true` antes del fix SSE; o backend sin recompilar (`make sqlc-generate` + reinicio Air) |
| Acordeón usuario vacío / 404 | Ruta `/api/v1/users/{id}/usage` no desplegada — revisar logs `gratiamesh` y rebuild |
| Agent runs sin tokens | Verificar versión con `llmgateway/usage_ctx.go` (acumulador en `POST /agents/{id}/run`) |

Fuentes en `usage_log.source`: `raw` (API/playground), `session` (chat UI), `agent` (agent run).

### AI-Lite / no-LLM shortcut

> Contexto (2026-08): el coste de inferencia **no escala linealmente** con la complejidad superficial del task (cf. análisis *From Tokenmaxxing to Token Rationing*, [TODO.md](../PUBLIC_ROADMAP.md)). Por defecto, **no enviar al LLM upstream** lo que tenga ruta determinista.

**Patrones a enrutar a script/parser antes que al LLM:**

| Task | Ruta AI-Lite | Por qué |
|------|--------------|---------|
| PDF → PPT / extract estructura visual | LibreOffice / `pdfcpu` / Tika | cientos de miles de tokens si se pide al LLM reconstruir layout |
| Conversión de formato (markdown, html, json, csv) | `pandoc`, scripts Go | deterministic regex/parser |
| OCR tabular / facturas | Tesseract o visión dedicada; **no** visión LLM salvo necesidad de razonamiento | Tesseract ≥95% en tablas estructuradas, $0 en tokens |
| Resumen ejecutivo de un único doc ≤ 4k palabras | script extractivo + heurística | sin razonamiento complejo, sin modelo |
| Normalización de campos (fechas, importes, NIFs) | regex + validador | deterministic |
| "Buscar la sección X" en docs del propio repo | `rg` / grep | RAG clásico es overkill |
| Clasificación 1-N cerrada | clasificador ligero (logística/SVM) o LLM tiny | LLM frontier para {spam/no-spam} es gasto inútil |

**Cómo aplicarlo en GratiaMesh:**

- Roadmap #1 (Tools): añadir `tool_type=no_op` o **routing policy** en `BuildToolset` para que, antes de elegir un LLM upstream, evalúe si hay un tool determinista (extractor/parser) que cubra el mismo intent.
- `OPERATIONS.md` § 1.1 / LangSmith ya tiene visibilidad de bifrost spans; añadir, cuando se implemente, span `tool.noop` para auditoría de coste evitado.
- `app_settings.cost_alerts_enabled` (placeholder para #14 Prom/Grafana) → activar alertas por *anomalía de consumo* (consumo real vs baseline del task; e.g. PDF→PPT > 5× baseline → aviso).

**Anti-patrón:** ofrecer "PDF → PPT" como caso de uso estrella. Es justo el ejemplo que Accenture cita como *token black hole* sin razonamiento real.

## 9. Comandos de Emergencia

```bash
# Detener todo
make dev-down

# Borrar volumen de PostgreSQL y reiniciar desde cero
docker volume rm v2_gratia_pgdata
make dev

# Reconstruir imagen desde cero
docker compose -f docker-compose.yml down
docker image rm v2-gratiamesh
make dev
```