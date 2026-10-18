-- name: CreateMCPServer :one
INSERT INTO gratia.mcp_servers (name, url, enabled, config)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetMCPServerByID :one
SELECT * FROM gratia.mcp_servers WHERE id = $1;

-- name: GetMCPServerByName :one
SELECT * FROM gratia.mcp_servers WHERE name = $1;

-- name: ListMCPServers :many
SELECT * FROM gratia.mcp_servers ORDER BY name;

-- name: UpdateMCPServer :one
UPDATE gratia.mcp_servers
SET name = $2, url = $3, enabled = $4, config = $5, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteMCPServer :exec
DELETE FROM gratia.mcp_servers WHERE id = $1;
