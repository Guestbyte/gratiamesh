-- name: CreateConfigImport :one
INSERT INTO gratia.config_imports (
    actor_user_id, status, secrets_mode, dry_run, strategy, replacements, source_s3_key, source_sha256, byte_size
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: GetConfigImportByID :one
SELECT * FROM gratia.config_imports
WHERE id = $1;

-- name: ListConfigImports :many
SELECT * FROM gratia.config_imports
ORDER BY created_at DESC
LIMIT $1 OFFSET $2;

-- name: CountConfigImports :one
SELECT count(*)::bigint FROM gratia.config_imports;

-- name: UpdateConfigImportCompleted :one
UPDATE gratia.config_imports
SET status = $2,
    plan = $3,
    error_message = NULL,
    completed_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateConfigImportFailed :one
UPDATE gratia.config_imports
SET status = 'failed',
    error_message = $2,
    plan = COALESCE(sqlc.narg('plan'), plan),
    completed_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;
