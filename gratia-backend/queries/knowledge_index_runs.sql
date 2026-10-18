-- name: InsertKnowledgeIndexRun :one
INSERT INTO gratia.knowledge_index_runs (
    knowledge_id, trigger, owner, status, started_at, finished_at, duration_secs, error_text, details
)
VALUES (
    $1, $2, $3, $4,
    COALESCE(sqlc.narg('started_at')::timestamptz, now()),
    sqlc.narg('finished_at'),
    COALESCE(sqlc.narg('duration_secs')::int, 0),
    sqlc.narg('error_text'),
    COALESCE(sqlc.narg('details')::jsonb, '{}'::jsonb)
)
RETURNING *;

-- name: FinishKnowledgeIndexRun :one
UPDATE gratia.knowledge_index_runs AS r
SET status = $3,
    finished_at = now(),
    duration_secs = $4,
    error_text = sqlc.narg('error_text'),
    details = COALESCE(sqlc.narg('details')::jsonb, r.details)
WHERE r.id = (
    SELECT ir.id FROM gratia.knowledge_index_runs AS ir
    WHERE ir.knowledge_id = $1
      AND ir.owner = $2
      AND ir.status = 'running'
    ORDER BY ir.started_at DESC
    LIMIT 1
)
RETURNING *;

-- name: ListKnowledgeIndexRuns :many
SELECT * FROM gratia.knowledge_index_runs
WHERE knowledge_id = $1
ORDER BY started_at DESC
LIMIT $2;

-- name: FailRunningIndexRunsForKnowledge :execrows
UPDATE gratia.knowledge_index_runs
SET status = 'failed',
    finished_at = now(),
    duration_secs = GREATEST(1, EXTRACT(EPOCH FROM (now() - started_at))::int),
    error_text = COALESCE(sqlc.narg('error_text'), 'stale index run recovered')
WHERE knowledge_id = $1
  AND status = 'running';

-- name: UpdateKnowledgeIndexRunProgress :one
UPDATE gratia.knowledge_index_runs AS r
SET details = COALESCE(r.details, '{}'::jsonb) || @details::jsonb
WHERE r.id = (
    SELECT ir.id FROM gratia.knowledge_index_runs AS ir
    WHERE ir.knowledge_id = @knowledge_id
      AND ir.status = 'running'
    ORDER BY ir.started_at DESC
    LIMIT 1
)
RETURNING *;
