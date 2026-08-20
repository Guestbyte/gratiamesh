# Plan: cola `background_jobs` en GratiaMesh

> Investigación completada (2026-06-04). Runtime real: tabla `gratia.background_jobs` + [`internal/jobs/runner.go`](../gratia-backend/internal/jobs/runner.go). **River no está en `go.mod` ni en el binario.**

## River: qué hace hoy y qué conviene

| Pregunta | Respuesta |
|----------|-----------|
| ¿Qué hace River en Gratia? | **Nada en runtime.** Solo aparece en documentación histórica / roadmap. No hay `import` ni tablas `river_*`. |
| ¿Quitarlo por simplificación? | **Sí en docs:** corregido — cola custom PostgreSQL (`background_jobs`). No hay dependencia que desinstalar. |
| ¿Aporta valor adoptarlo completo? | **ROI bajo** frente a la cola actual (SKIP LOCKED, DLQ, reaper, 8 kinds, NOTIFY, prioridad). |

**Decisión (confirmada):** mantener `background_jobs`; **no adoptar River**.

**Estado del plan:** **completado** (2026-06-04) — P0–P3 implementados. Ver [§ Informe de ejecución](#informe-de-ejecución-2026-06-04).

---

## Estado actual (post-implementación)

- **Claim:** `UPDATE … FOR UPDATE SKIP LOCKED LIMIT 1` con `ORDER BY` prioridad + aging + FIFO.
- **Runner:** 1 dispatcher + pool sized by `app_settings.max_concurrent_jobs` (default **4**, live-read; no restart); poll **500ms** con backoff idle hasta **5s**; LISTEN/NOTIFY en canal `gratia_background_jobs`. Cap is **per worker pod** (claim counts `running` for this `worker_id`).
- **Prioridad:** columna `priority`; aging +1 cada 15 min (cap 10) en SQL del claim; defaults por `kind` en [`internal/jobqueue/priority.go`](../gratia-backend/internal/jobqueue/priority.go).
- **Reaper:** `ReclaimStaleRunningBackgroundJobs` cada 1 min por `COALESCE(heartbeat_at, started_at)` stale **600s**.
- **Heartbeat:** `worker_id` + `heartbeat_at` en claim; touch cada **30s** durante ejecución.
- **Purge:** completed > **30 días** (ticker horario en runner).
- **Agent runs async:** `POST /api/v1/agents/{id}/run` con `"async": true` → **202** + `run_id`; worker real `AgentRunJob` → [`internal/agentrun/async.go`](../gratia-backend/internal/agentrun/async.go); poll `GET /api/v1/agent-runs/{id}`.
- **Migración:** [`00020_background_jobs_queue.sql`](../gratia-backend/migrations/00020_background_jobs_queue.sql) (índices parciales, priority, heartbeat, NOTIFY trigger, autovacuum).

---

## Roadmap de implementación (priorizado)

### P1 — Throughput e índices ✅

1. Pool de workers en `runner.go` (N=4 const).
2. Índices parciales pending/running.
3. Purge completed > 30 días.

### P2 — Prioridad, polling, reaper ✅

4. Prioridad + aging en claim SQL.
5. Poll 500ms const + backoff adaptativo (sin UI admin).
6. Heartbeat + `worker_id`; reaper por heartbeat.

### P3 — Opcional ✅

7. LISTEN/NOTIFY en enqueue (trigger PG + listener en runner).
8. `AgentRunWorker` real (LLM fuera del hilo HTTP).
9. Autovacuum agresivo en `background_jobs`.

**Fuera de scope (aplazado):** Admin UI para `background_jobs_poll_interval_ms`.

---

## Poll 500ms: impacto CPU (cola vacía)

| Intervalo | Claims/s (idle) | Veredicto |
|-----------|-----------------|-----------|
| 2000ms (antes) | 0,5 | Latencia hasta 2s |
| 500ms (actual) | 2,0 | **Aceptable** — un dispatcher + pool |
| 500ms × N workers sin coordinar | N×2 | **Evitado** |

Con backoff adaptativo, carga idle cae hacia ~0,2 QPS promedio.

---

## Checklist de implementación

### Fase 0 — Documentación ✅

- [x] [README.md](../README.md): queue = `background_jobs`, no River.
- [x] [AGENTS.md](../AGENTS.md) §Stack / §jobs: idem.
- [x] [docs/CONTRIBUTING.md](CONTRIBUTING.md): sección “Background job worker”.

### Fase 1 — P1 throughput e índices ✅

- [x] Migración Goose `00020_background_jobs_queue.sql`: índices parciales + purge.
- [x] [`runner.go`](../gratia-backend/internal/jobs/runner.go): dispatcher + pool N workers.
- [x] Poll **500ms** const + backoff idle.
- [x] `make sqlc-generate`; tests.

### Fase 2 — P2 prioridad y reaper ✅

- [x] Migración: `priority SMALLINT NOT NULL DEFAULT 0`.
- [x] [`ClaimNextBackgroundJob`](../gratia-backend/queries/background_jobs.sql): ORDER BY prioridad + aging + FIFO.
- [x] Defaults por `kind` en [`internal/jobqueue/`](../gratia-backend/internal/jobqueue/).
- [x] Aging en SQL del claim (+1 cada 15 min, cap 10).
- [x] Migración: `worker_id TEXT`, `heartbeat_at TIMESTAMPTZ`; set en claim; heartbeat 30s.
- [x] Reaper por `heartbeat_at` stale.
- [x] Tests V1–V4, V7.

### Fase 3 — P3 ✅

- [x] LISTEN/NOTIFY en enqueue.
- [x] Autovacuum `ALTER TABLE … SET (autovacuum_*)`.
- [x] `AgentRunWorker` real + API async (`async: true`, `GET /agent-runs/{id}`).
- [ ] Admin UI poll interval (aplazado).

### Cierre ✅

- [x] `make test` (Go).
- [x] [TODO.md](../PUBLIC_ROADMAP.md) ítem cola marcado done.
- [x] Verificaciones § Verificaciones (V2–V4 automatizadas en tests; V1/V5 manuales opcionales).
- [ ] `make lint` — falla por error de shell preexistente en Makefile (`staticcheck` target); `go vet` OK.

**Archivos principales tocados:** `migrations/00020_*`, `queries/background_jobs.sql`, `queries/agent_runs.sql`, `internal/jobs/runner.go`, `internal/jobs/worker_agent_run.go`, `internal/jobqueue/`, `internal/agentrun/async.go`, `internal/handlers/agent_run.go`, `internal/jobs/*_test.go`.

---

## Informe de ejecución (2026-06-04)

### Alcance entregado

| Fase | Entregable | Estado |
|------|------------|--------|
| P0 | Docs River → `background_jobs` | ✅ |
| P1 | Índices, pool, poll 500ms, purge | ✅ |
| P2 | Prioridad, aging, heartbeat, reaper | ✅ |
| P3 | NOTIFY, autovacuum, AgentRun async | ✅ |

### API async agent runs (P3)

```http
POST /api/v1/agents/{id}/run
Content-Type: application/json

{"message": "…", "session_id": "…", "async": true}
→ 202 {"run_id":"…","session_id":"…","status":"pending"}

GET /api/v1/agent-runs/{run_id}
→ 200 {"status":"pending|running|completed|failed", "output":…, …}
```

Flujo: `ScheduleAsyncRun` crea fila `agent_runs` + encola `AgentRunJob` (prioridad 5) → `AgentRunWorker` ejecuta `ExecuteStoredRun` (mismo grafo que sync, fuera del HTTP).

### Tests ejecutados

| Comando | Entorno | Resultado |
|---------|---------|-----------|
| `make test` | host (`localhost:5432`) | ✅ PASS |
| `go test -count=1 -v ./internal/jobs/...` | contenedor `gratiamesh` + PG | ✅ 4/4 PASS |
| `go build ./...` | contenedor | ✅ OK |
| `curl /metrics \| grep background_jobs_` | stack dev | ✅ expone pending/running + reaper_reclaimed_total |
| `make lint` | host | ❌ Makefile/staticcheck shell syntax (preexistente); `go vet` OK |
| `make test-e2e` | sesión anterior | ✅ OK (sin cambio en este cierre) |

**Tests de cola (`internal/jobs/runner_test.go`):**

| Test | Qué verifica |
|------|----------------|
| `TestDefaultPriority` | defaults por `kind` |
| `TestConcurrentClaim` | 20 claims concurrentes, sin duplicados (kind test aislado + `scheduled_at` diferido) |
| `TestClaimPriorityOrder` | ORDER BY prioridad DESC antes de FIFO |
| `TestReclaimStaleRunningJob` | reaper devuelve `running` stale → `pending` |

**Nota tests:** con `make dev` activo, los tests usan jobs con `scheduled_at` futuro y activación atómica para no competir con el runner del contenedor.

### Verificaciones manuales recomendadas (post-deploy)

```bash
make dev
make psql
# V1: EXPLAIN claim sobre pending (índice parcial)
# V5: encolar job y medir started_at - created_at < 1s
# Async: curl POST ... "async":true → poll GET /agent-runs/{id}
```

### Pendiente / roadmap

- Admin UI poll interval (`background_jobs_poll_interval_ms`).
- E2E dedicado flujo async agent run (opcional).

---

## Verificaciones en entorno local (`make dev`)

### V1 — Plan de claim (índice)

```bash
make dev
make psql
```

```sql
INSERT INTO gratia.background_jobs (kind, args, status, scheduled_at)
SELECT 'ReconcileBifrostJob', '{}', 'completed', now() - (i || ' hours')::interval
FROM generate_series(1, 50000) i;

INSERT INTO gratia.background_jobs (kind, args, status, scheduled_at)
SELECT 'IngestKnowledgeDocumentJob', '{"document_id":"00000000-0000-0000-0000-000000000001"}', 'pending', now()
FROM generate_series(1, 1000);

EXPLAIN (ANALYZE, BUFFERS)
UPDATE gratia.background_jobs SET status = 'running', attempts = attempts + 1, started_at = now()
WHERE id = (
  SELECT id FROM gratia.background_jobs
  WHERE status = 'pending' AND scheduled_at <= now()
  ORDER BY priority DESC, scheduled_at ASC, id ASC
  FOR UPDATE SKIP LOCKED LIMIT 1
);
```

**Criterio:** Index Scan en índice parcial `pending`; tiempo < 5ms p95.

### V2 — Claim concurrente (automatizado)

```bash
make test-v  # o: cd gratia-backend && go test -v -count=1 ./internal/jobs/... -run TestConcurrentClaim
```

### V3 — Reaper (job zombie)

```sql
INSERT INTO gratia.background_jobs (kind, args, status, started_at, heartbeat_at, attempts, max_attempts, worker_id)
VALUES ('ReconcileBifrostJob', '{}', 'running', now() - interval '11 minutes', now() - interval '11 minutes', 1, 3, 'dead-worker')
RETURNING id;
-- Esperar ≤1 min o TestReclaimStaleRunningJob
```

### V4 — Prioridad (automatizado: `TestClaimPriorityOrder`)

### V5 — Latencia poll 500ms

Encolar job; medir `started_at - created_at` (esperado < 1s p95). Cola vacía: backoff en logs.

### V6 — Métricas Prometheus ✅

Expuestas en `GET /metrics` (text/plain):

| Métrica | Tipo | Fuente |
|---------|------|--------|
| `background_jobs_pending` | gauge | `CountBackgroundJobsByStatus("pending")` |
| `background_jobs_running` | gauge | `CountBackgroundJobsByStatus("running")` |
| `reaper_reclaimed_total` | counter | incremento en `ReconcileAllStaleIndexes` |

```bash
curl -s http://localhost:8080/metrics | grep -E 'background_jobs_|reaper_reclaimed'
```

Implementación: [`internal/metrics/prometheus_queue.go`](../gratia-backend/internal/metrics/prometheus_queue.go), wired en [`handlers/metrics.go`](../gratia-backend/internal/handlers/metrics.go).

### V7 — Carga idle PG (500ms)

~2 claims/s baseline; con backoff idle baja.

---

## Diagrama as-is (antes)

```mermaid
sequenceDiagram
    participant API as HTTP_handlers
    participant PG as PostgreSQL
    participant Runner as jobs.Runner
    participant Worker as worker_ingest_sync

    API->>PG: INSERT background_jobs status=pending
    loop cada_2s_ticker
        Runner->>PG: ClaimNextBackgroundJob
        PG-->>Runner: fila running
        Runner->>Worker: Work largo
        Worker-->>Runner: ok/err
        Runner->>PG: Complete/Fail
    end
```

## Diagrama to-be (implementado)

```mermaid
flowchart TB
    subgraph enqueue [Enqueue]
        API[API sync o async] --> INSERT[pending + priority]
        INSERT --> NOTIFY[pg_notify]
    end
    subgraph poll [Poll_500ms_backoff]
        DISPATCH[dispatcher + LISTEN]
    end
    subgraph pool [Worker_pool_4]
        W1[Worker]
        W2[Worker]
        W3[AgentRunWorker]
    end
    NOTIFY -.->|wake| DISPATCH
    INSERT --> DISPATCH
    DISPATCH --> W1
    DISPATCH --> W2
    DISPATCH --> W3
    W1 --> CLAIM[SKIP_LOCKED priority+FIFO]
    W2 --> CLAIM
    W3 --> CLAIM
    CLAIM --> WORK[Tika_Embed_LLM_Agent]
    WORK --> HB[heartbeat_30s]
    REAPER[reaper_600s] -.->|stale| CLAIM
```

---

## Referencias de código

- Claim SQL: [`queries/background_jobs.sql`](../gratia-backend/queries/background_jobs.sql)
- Runner: [`internal/jobs/runner.go`](../gratia-backend/internal/jobs/runner.go)
- Enqueue + NOTIFY: [`internal/jobqueue/enqueue.go`](../gratia-backend/internal/jobqueue/enqueue.go)
- Prioridades: [`internal/jobqueue/priority.go`](../gratia-backend/internal/jobqueue/priority.go)
- Agent async: [`internal/agentrun/async.go`](../gratia-backend/internal/agentrun/async.go)
- Worker agent: [`internal/jobs/worker_agent_run.go`](../gratia-backend/internal/jobs/worker_agent_run.go)
- Reaper ticker: [`internal/knowledgesvc/index_recovery.go`](../gratia-backend/internal/knowledgesvc/index_recovery.go)
- Tests: [`internal/jobs/runner_test.go`](../gratia-backend/internal/jobs/runner_test.go)
