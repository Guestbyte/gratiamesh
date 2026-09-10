# Plan: dedupe de background jobs en GratiaMesh

> **Estado:** ✅ implementado (`83c1ae51`) · **Prioridad:** media (cerrada)
> **Motivación:** análisis "Temporal vs current jobs" → los jobs ya son resilientes a restarts (claim SKIP LOCKED + heartbeat + reaper). El gap real no es resiliencia, es **duplicidad de ejecución** cuando un mismo trabajo se dispara más de una vez (retry manual + reaper, trigger + schedule, admin reprocess).
> **Decisión:** añadir `dedupe_key` a `background_jobs` (índice único parcial) — sin checkpoints, sin sagas, sin cambios al runner.
>
> **Entregado:** mig `00086` · `EnqueueBackgroundJobDedupe` · `jobqueue.EnqueueOpts.DedupeKey` · call sites webhook / S3 / extract · tests `internal/jobqueue/enqueue_test.go` + `internal/webhooks/dedupe_e2e_test.go`. Convención de uso en [`CONTRIBUTING.md`](CONTRIBUTING.md) (§ background jobs).

---

## 1. Problema

Un mismo job puede quedar encolado dos veces (o ejecutarse dos veces) hoy:

| Flujo | Causa del duplicado | Efecto |
|-------|---------------------|--------|
| `WebhookDeliveryJob` | `delivery_id` se encola en 4 call sites; retry manual del admin mientras el job está `running` | **Mismo POST externo 2 veces** (efecto no idempotente) |
| `SyncKnowledgeS3Job` | trigger manual + schedule + reaper pueden solaparse en fases | list/tombstone repetidos |
| `ExtractEntitiesJob` | mismo `(graph, chunk)` de un reindex concurrente | extracción LLM duplicada (costo) |

El runner ya **nunca ejecuta dos veces el mismo job** (claim atómico `FOR UPDATE SKIP LOCKED`). El duplicado está en el **enqueue**: nada impide insertar una segunda fila `pending` con el mismo trabajo.

## 2. Solución: `dedupe_key`

- Columna `dedupe_key TEXT` en `gratia.background_jobs`.
- Índice único parcial: `UNIQUE (dedupe_key) WHERE dedupe_key IS NOT NULL AND status IN ('pending','running')`.
- Enqueue con `ON CONFLICT ... DO NOTHING`: si ya hay una fila `pending`/`running` con la misma clave, no se inserta duplicado.
- La clave se libera al pasar a `completed`/`failed` (fuera del índice parcial) → permite re-encolar deliberadamente después de fallo.

## 3. Diseño

### Migración `00086_job_dedupe_key.sql`

```sql
ALTER TABLE gratia.background_jobs ADD COLUMN IF NOT EXISTS dedupe_key TEXT;
CREATE UNIQUE INDEX IF NOT EXISTS uq_background_jobs_dedupe_pending_running
    ON gratia.background_jobs (dedupe_key)
    WHERE dedupe_key IS NOT NULL AND status IN ('pending','running');
```

### Query sqlc `EnqueueBackgroundJobDedupe`

```sql
-- name: EnqueueBackgroundJobDedupe :one
INSERT INTO gratia.background_jobs (kind, args, max_attempts, scheduled_at, priority, dedupe_key)
VALUES ($1, $2, $3, COALESCE(sqlc.narg('scheduled_at')::timestamptz, now()), COALESCE(sqlc.narg('priority')::smallint, 0), sqlc.narg('dedupe_key'))
ON CONFLICT (dedupe_key) WHERE dedupe_key IS NOT NULL AND status IN ('pending','running')
DO NOTHING
RETURNING *;
```

Nota: `ON CONFLICT` con índice parcial requiere especificar la misma `WHERE` en el `ON CONFLICT` clause.

### `internal/jobqueue/` — nueva API

```go
type EnqueueOpts struct {
    At        time.Time
    Priority  int16 // 0 → DefaultPriority(kind)
    DedupeKey string
}

func Enqueue(ctx, q, kind, args, maxAttempts) error               // delega con opts vacíos
func EnqueueWithOpts(ctx, q, kind, args, maxAttempts, opts) error
func EnqueueReturningWithOpts(ctx, q, kind, args, maxAttempts, opts) (db.GratiaBackgroundJob, error)
```

- Si `opts.DedupeKey == ""` → comportamiento actual (`EnqueueBackgroundJob`).
- Si no → `EnqueueBackgroundJobDedupe`. `pgx.ErrNoRows` (conflicto) → devolver `(zero, nil)` sin error: "ya en cola" es un no-op deliberado.

Para distinguir "ya en cola" de "error real", `EnqueueReturningWithOpts` devuelve la fila; callers que necesiten saber si hubo conflicto pueden comparar `row.ID == 0`.

### Call sites a aplicar

| Archivo | DedupeKey |
|---|---|
| `internal/webhooks/emit.go` | `"webhook:"+delivery.ID.String()` |
| `internal/webhooks/outbound_payload.go` | `"webhook:"+delivery.ID.String()` |
| `internal/handlers/webhooks_subscriptions_admin.go` | `"webhook:"+delivery.ID.String()` |
| `internal/tools/platform/manage_webhooks.go` | `"webhook:"+delivery.ID.String()` |
| `internal/knowledgesvc/s3sync_run.go` | `"s3:"+knowledge_id+":"+phase` |
| `internal/knowledgesvc/graph_extraction_enqueue.go` | `"extract:"+graphID+":"+chunkID` |

## 4. Qué NO incluye

- Checkpoints (`resume` desde mitad) — para "no rehacer trabajo"; no es el objetivo.
- Sagas/compensación — rollback de efectos parciales; no es el objetivo.
- `parent_job_id` — encadenamiento; no es el objetivo.
- Cambios al runner / claim — el dedupe se resuelve en enqueue.

## 5. Verificación

| Paso | Cómo |
|---|---|
| Migraciones | `make dev` aplica Goose + índice (o arranque local) |
| Unit | `go test ./internal/jobqueue/... ./internal/jobs/... -cover` |
| Dedupe | Encolar 2 webhook same delivery → 1 row pending |
| E2E | Webhook disparado 2× → 1 delivery (ver `webhooks` tests) |
| `make test` | suite completa con la migración nueva |

## 6. Complejidad / LOC

| Ítem | Complejidad | ~LOC | Riesgo | Superficie |
|---|---|---|---|---|
| Migración + índice | `S` | ~15 SQL | bajo | `migrations/00086_*` |
| Query sqlc + `EnqueueWithOpts` | `S` | ~60 | medio | `queries/background_jobs.sql`, `internal/jobqueue/` |
| Aplicar a webhook (4 sites) | `S` | ~30 | medio | `internal/webhooks/`, `handlers/`, `tools/platform/` |
| S3 + extract | `S` | ~20 | medio-alto | `knowledgesvc/` |
| **Total** | `S` | **~130–180** | medio | backend |