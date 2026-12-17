-- name: ListBackgroundJobKindPolicies :many
SELECT * FROM gratia.background_job_kind_policy
ORDER BY kind;

-- name: GetBackgroundJobKindPolicy :one
SELECT * FROM gratia.background_job_kind_policy
WHERE kind = $1;

-- name: UpsertBackgroundJobKindPolicy :one
INSERT INTO gratia.background_job_kind_policy (kind, paused, description, pause_reason, paused_by)
VALUES (
    @kind,
    @paused,
    COALESCE(NULLIF(trim(@description), ''), ''),
    @pause_reason,
    @paused_by
)
ON CONFLICT (kind) DO UPDATE
SET paused = EXCLUDED.paused,
    description = COALESCE(NULLIF(trim(EXCLUDED.description), ''), background_job_kind_policy.description),
    pause_reason = EXCLUDED.pause_reason,
    paused_by = EXCLUDED.paused_by,
    updated_at = now()
RETURNING *;

-- name: IsBackgroundJobKindPaused :one
SELECT COALESCE(
    (SELECT paused FROM gratia.background_job_kind_policy WHERE kind = $1),
    false
)::boolean;

-- name: UpsertBackgroundJobKindMaxRunning :one
-- max_running NULL = unlimited. Clamped by the Go caller (1–32 when set).
INSERT INTO gratia.background_job_kind_policy (kind, description, max_running)
VALUES (@kind, COALESCE(NULLIF(trim(@description), ''), ''), sqlc.narg(max_running))
ON CONFLICT (kind) DO UPDATE
SET max_running = EXCLUDED.max_running,
    updated_at = now()
RETURNING *;
