-- name: CreateTool :one
INSERT INTO gratia.tools (name, tool_type, description, config, enabled)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetToolByID :one
SELECT * FROM gratia.tools WHERE id = $1;

-- name: ListTools :many
SELECT * FROM gratia.tools ORDER BY name;

-- name: UpdateTool :one
UPDATE gratia.tools
SET name = $2, tool_type = $3, description = $4, config = $5, enabled = $6, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteTool :exec
DELETE FROM gratia.tools WHERE id = $1;

-- name: ListToolsForAgent :many
SELECT t.* FROM gratia.tools t
JOIN gratia.agent_tools at ON at.tool_id = t.id
WHERE at.agent_id = $1 AND t.enabled = true;

-- name: ClearAgentTools :exec
DELETE FROM gratia.agent_tools WHERE agent_id = $1;

-- name: AddAgentTool :exec
INSERT INTO gratia.agent_tools (agent_id, tool_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteAgentTool :exec
DELETE FROM gratia.agent_tools WHERE agent_id = $1 AND tool_id = $2;
