-- name: EnqueueBackgroundJob :one
INSERT INTO gratia.background_jobs (kind, args, max_attempts, scheduled_at)
VALUES ($1, $2, $3, COALESCE(sqlc.narg('scheduled_at')::timestamptz, now()))
RETURNING *;

-- name: ClaimNextBackgroundJob :one
UPDATE gratia.background_jobs
SET status = 'running', attempts = attempts + 1, started_at = now()
WHERE id = (
    SELECT id FROM gratia.background_jobs
    WHERE status = 'pending' AND scheduled_at <= now()
    ORDER BY scheduled_at ASC
    FOR UPDATE SKIP LOCKED
    LIMIT 1
)
RETURNING *;

-- name: CompleteBackgroundJob :exec
UPDATE gratia.background_jobs
SET status = 'completed', completed_at = now()
WHERE id = $1;

-- name: FailBackgroundJob :exec
UPDATE gratia.background_jobs
SET status = CASE WHEN attempts >= max_attempts THEN 'failed' ELSE 'pending' END,
    last_error = $2,
    scheduled_at = CASE WHEN attempts >= max_attempts THEN scheduled_at ELSE now() + interval '30 seconds' END
WHERE id = $1;
