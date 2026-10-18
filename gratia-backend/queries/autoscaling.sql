-- name: InsertAutoscalingEvent :one
INSERT INTO gratia.autoscaling_events (
    target_type,
    target_id,
    target_name,
    observed,
    previous_replicas,
    desired_replicas,
    applied_replicas,
    reason,
    dry_run
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: LastAutoscalingEventForTarget :one
SELECT * FROM gratia.autoscaling_events
WHERE target_type = $1 AND target_name = $2
ORDER BY created_at DESC
LIMIT 1;

-- name: CountAutoscalingQueueDepth :one
SELECT COUNT(*)::bigint FROM gratia.background_jobs
WHERE status IN ('pending', 'running')
  AND kind <> 'AutoscaleReconcileJob';

-- name: OldestPendingJobAgeSeconds :one
SELECT COALESCE(
    EXTRACT(EPOCH FROM (now() - MIN(scheduled_at)))::bigint,
    0
)::bigint
FROM gratia.background_jobs
WHERE status = 'pending'
  AND kind <> 'AutoscaleReconcileJob';

-- name: PurgeOldAutoscalingEvents :execrows
DELETE FROM gratia.autoscaling_events
WHERE created_at < now() - ($1::int * interval '1 day');

-- name: ListAutoscalingEvents :many
SELECT *
FROM gratia.autoscaling_events
WHERE (
    sqlc.narg('target_type')::text IS NULL
    OR sqlc.narg('target_type')::text = ''
    OR target_type = sqlc.narg('target_type')::text
  )
  AND (
    sqlc.narg('dry_run_filter')::text IS NULL
    OR sqlc.narg('dry_run_filter')::text = ''
    OR sqlc.narg('dry_run_filter')::text = 'all'
    OR (sqlc.narg('dry_run_filter')::text = 'true' AND dry_run = true)
    OR (sqlc.narg('dry_run_filter')::text = 'false' AND dry_run = false)
  )
ORDER BY created_at DESC
LIMIT sqlc.arg('limit') OFFSET sqlc.arg('offset');

-- name: CountAutoscalingEvents :one
SELECT COUNT(*)::bigint
FROM gratia.autoscaling_events
WHERE (
    sqlc.narg('target_type')::text IS NULL
    OR sqlc.narg('target_type')::text = ''
    OR target_type = sqlc.narg('target_type')::text
  )
  AND (
    sqlc.narg('dry_run_filter')::text IS NULL
    OR sqlc.narg('dry_run_filter')::text = ''
    OR sqlc.narg('dry_run_filter')::text = 'all'
    OR (sqlc.narg('dry_run_filter')::text = 'true' AND dry_run = true)
    OR (sqlc.narg('dry_run_filter')::text = 'false' AND dry_run = false)
  );

-- name: AutoscalingEventsSummary :many
SELECT target_type, COUNT(*)::bigint AS count
FROM gratia.autoscaling_events
WHERE created_at > now() - interval '24 hours'
GROUP BY target_type;

-- name: AutoscalingEventsOutcomeSummary :many
SELECT
    CASE
        WHEN applied_replicas IS NOT NULL THEN 'applied'
        WHEN reason ILIKE '%cooldown%' OR reason ILIKE '%stabilization%' THEN 'blocked'
        WHEN dry_run THEN 'dry_run'
        ELSE 'other'
    END AS outcome,
    COUNT(*)::bigint AS count
FROM gratia.autoscaling_events
WHERE created_at > now() - interval '24 hours'
GROUP BY 1;

-- name: SandboxInvocationWindowStats :one
-- Aggregates tool_invocations for one MCP server name over the last $2 seconds.
SELECT
    COUNT(*)::bigint AS invokes,
    COALESCE(
        (percentile_cont(0.95) WITHIN GROUP (ORDER BY latency_ms))::float8,
        0
    )::float8 AS p95_latency_ms,
    COALESCE(
        AVG(CASE WHEN NOT ok THEN 1.0 ELSE 0.0 END),
        0
    )::float8 AS error_rate
FROM gratia.tool_invocations
WHERE mcp_server = sqlc.arg(mcp_server)::text
  AND created_at > now() - (sqlc.arg(window_sec)::int * interval '1 second');

-- name: UpsertAutoscalingLiveSignal :one
INSERT INTO gratia.autoscaling_live_signals (target_type, observed, updated_at)
VALUES (sqlc.arg(target_type), sqlc.arg(observed), now())
ON CONFLICT (target_type) DO UPDATE
SET observed = EXCLUDED.observed,
    updated_at = now()
RETURNING *;

-- name: GetAutoscalingLiveSignal :one
SELECT target_type, observed, updated_at
FROM gratia.autoscaling_live_signals
WHERE target_type = sqlc.arg(target_type);
