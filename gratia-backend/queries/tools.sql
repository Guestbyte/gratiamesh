-- name: CreateTool :one
INSERT INTO gratia.tools (name, tool_type, description, config, enabled, group_id, tags)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetToolByID :one
SELECT * FROM gratia.tools WHERE id = $1;

-- name: GetToolByName :one
SELECT * FROM gratia.tools WHERE name = $1;

-- name: ListTools :many
SELECT * FROM gratia.tools ORDER BY name;

-- name: ListToolsByGroup :many
SELECT * FROM gratia.tools WHERE group_id = $1 ORDER BY name;

-- name: UpdateTool :one
UPDATE gratia.tools
SET name = $2, tool_type = $3, description = $4, config = $5, enabled = $6,
    group_id = $7, tags = $8, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteTool :exec
DELETE FROM gratia.tools WHERE id = $1;

-- name: ListDirectToolsForAgent :many
SELECT t.* FROM gratia.tools t
JOIN gratia.agent_tools at ON at.tool_id = t.id
WHERE at.agent_id = $1 AND t.enabled = true
ORDER BY t.name;

-- name: ListEffectiveToolsForAgent :many
SELECT DISTINCT t.* FROM gratia.tools t
WHERE t.enabled = true
  AND (
    EXISTS (
      SELECT 1 FROM gratia.agent_tools at
      WHERE at.agent_id = sqlc.arg('agent_id') AND at.tool_id = t.id
    )
    OR EXISTS (
      SELECT 1 FROM gratia.agent_tool_groups atg
      WHERE atg.agent_id = sqlc.arg('agent_id') AND atg.group_id = t.group_id
    )
  )
ORDER BY t.name;

-- name: ClearAgentTools :exec
DELETE FROM gratia.agent_tools WHERE agent_id = $1;

-- name: AddAgentTool :exec
INSERT INTO gratia.agent_tools (agent_id, tool_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteAgentTool :exec
DELETE FROM gratia.agent_tools WHERE agent_id = $1 AND tool_id = $2;

-- name: ListDisabledDirectToolsForAgent :many
SELECT t.id, t.name, t.tool_type FROM gratia.tools t
JOIN gratia.agent_tools at ON at.tool_id = t.id
WHERE at.agent_id = $1 AND t.enabled = false
ORDER BY t.name;
