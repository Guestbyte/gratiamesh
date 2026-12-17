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
