-- name: CreateSandbox :one
INSERT INTO gratia.sandboxes (name, runtime_language, status, mcp_server_id, internal_base_url, config)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: GetSandboxByID :one
SELECT * FROM gratia.sandboxes WHERE id = $1;

-- name: GetSandboxByName :one
SELECT * FROM gratia.sandboxes WHERE name = $1;

-- name: ListSandboxes :many
SELECT * FROM gratia.sandboxes ORDER BY name;

-- name: ListRunningSandboxes :many
SELECT * FROM gratia.sandboxes WHERE status = 'running' ORDER BY name;

-- name: UpdateSandbox :one
UPDATE gratia.sandboxes
SET name = $2,
    runtime_language = $3,
    status = $4,
    mcp_server_id = $5,
    internal_base_url = $6,
    config = $7,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: PublishSandbox :one
UPDATE gratia.sandboxes
SET published_snapshot = $2,
    published_at = now(),
    status = 'running',
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteSandbox :exec
DELETE FROM gratia.sandboxes WHERE id = $1;
