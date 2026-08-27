-- name: CreateConfigExport :one
INSERT INTO gratia.config_exports (
    actor_user_id, status, secrets_mode, scope, mirror_meta
) VALUES (
    $1, 'pending', $2, $3, $4
)
RETURNING *;

-- name: GetConfigExportByID :one
SELECT * FROM gratia.config_exports
WHERE id = $1;

-- name: ListConfigExports :many
SELECT * FROM gratia.config_exports
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountConfigExports :one
SELECT count(*)::bigint FROM gratia.config_exports;

-- name: UpdateConfigExportRunning :one
UPDATE gratia.config_exports
SET status = 'running',
    job_id = COALESCE(sqlc.narg('job_id'), job_id),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateConfigExportCompleted :one
UPDATE gratia.config_exports
SET status = 'completed',
    s3_key = $2,
    content_type = $3,
    byte_size = $4,
    sha256 = $5,
    error_message = NULL,
    completed_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateConfigExportFailed :one
UPDATE gratia.config_exports
SET status = 'failed',
    error_message = $2,
    completed_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateConfigExportMirrorMeta :one
UPDATE gratia.config_exports
SET mirror_meta = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;
