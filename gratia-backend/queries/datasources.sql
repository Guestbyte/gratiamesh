-- name: CreateDatasource :one
INSERT INTO gratia.datasources (name, kind, config, status)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetDatasourceByID :one
SELECT * FROM gratia.datasources WHERE id = $1;

-- name: ListDatasources :many
SELECT * FROM gratia.datasources ORDER BY created_at DESC;

-- name: UpdateDatasource :one
UPDATE gratia.datasources
SET name = $2, kind = $3, config = $4, status = $5, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateDatasourceProbeResult :exec
UPDATE gratia.datasources
SET status = $2, last_probed_at = now(), last_probe_error = $3, updated_at = now()
WHERE id = $1;

-- name: DeleteDatasource :exec
DELETE FROM gratia.datasources WHERE id = $1;

-- name: CountDatasources :one
SELECT COUNT(*) FROM gratia.datasources;
