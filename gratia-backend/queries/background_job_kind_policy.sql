-- name: ListBackgroundJobKindPolicies :many
SELECT * FROM gratia.background_job_kind_policy
ORDER BY kind;

-- name: GetBackgroundJobKindPolicy :one
SELECT * FROM gratia.background_job_kind_policy
WHERE kind = $1;

-- name: UpsertBackgroundJobKindPolicy :one
INSERT INTO gratia.background_job_kind_policy (kind, paused, description)
VALUES ($1, $2, COALESCE(NULLIF(trim($3), ''), ''))
ON CONFLICT (kind) DO UPDATE
SET paused = EXCLUDED.paused,
    description = COALESCE(NULLIF(trim(EXCLUDED.description), ''), background_job_kind_policy.description),
    updated_at = now()
RETURNING *;

-- name: IsBackgroundJobKindPaused :one
SELECT COALESCE(
    (SELECT paused FROM gratia.background_job_kind_policy WHERE kind = $1),
    false
)::boolean;
