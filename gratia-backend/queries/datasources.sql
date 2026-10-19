-- name: CreateDatasource :one
INSERT INTO gratia.datasources (name, slug, kind, config, status, config_secret_enc)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetDatasourceByID :one
SELECT * FROM gratia.datasources WHERE id = $1;

-- name: GetDatasourceBySlug :one
SELECT * FROM gratia.datasources WHERE slug = $1;

-- name: ListDatasources :many
SELECT * FROM gratia.datasources ORDER BY created_at DESC;

-- name: UpdateDatasource :one
UPDATE gratia.datasources
SET name = $2, slug = $3, kind = $4, config = $5, status = $6, config_secret_enc = $7, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListDatasourcesWithPlainSecrets :many
SELECT id, config, config_secret_enc FROM gratia.datasources
WHERE config_secret_enc IS NULL
LIMIT $1;

-- name: SealDatasourceConfig :exec
UPDATE gratia.datasources
SET config = $2, config_secret_enc = $3, updated_at = now()
WHERE id = $1;

-- name: UpdateDatasourceProbeResult :exec
UPDATE gratia.datasources
SET status = $2, last_probed_at = now(), last_probe_error = $3, updated_at = now()
WHERE id = $1;

-- name: DeleteDatasource :exec
DELETE FROM gratia.datasources WHERE id = $1;

-- name: CountDatasources :one
SELECT COUNT(*) FROM gratia.datasources;
