-- name: CreateToolGroup :one
INSERT INTO gratia.tool_groups (name, slug, description, is_system)
VALUES ($1, $2, $3, false)
RETURNING *;

-- name: GetToolGroupByID :one
SELECT * FROM gratia.tool_groups WHERE id = $1;

-- name: GetToolGroupBySlug :one
SELECT * FROM gratia.tool_groups WHERE slug = $1;

-- name: ListToolGroups :many
SELECT * FROM gratia.tool_groups ORDER BY is_system DESC, name;

-- name: UpdateToolGroup :one
UPDATE gratia.tool_groups
SET name = $2, description = $3, updated_at = now()
WHERE id = $1 AND is_system = false
RETURNING *;

-- name: DeleteToolGroup :execrows
DELETE FROM gratia.tool_groups WHERE id = $1 AND is_system = false;

-- name: CountToolsInGroup :one
SELECT COUNT(*)::bigint FROM gratia.tools WHERE group_id = $1;

-- name: ListAgentToolGroups :many
SELECT g.* FROM gratia.tool_groups g
JOIN gratia.agent_tool_groups atg ON atg.group_id = g.id
WHERE atg.agent_id = $1
ORDER BY g.name;

-- name: ClearAgentToolGroups :exec
DELETE FROM gratia.agent_tool_groups WHERE agent_id = $1;

-- name: AddAgentToolGroup :exec
INSERT INTO gratia.agent_tool_groups (agent_id, group_id) VALUES ($1, $2)
ON CONFLICT DO NOTHING;

-- name: DeleteAgentToolGroup :exec
DELETE FROM gratia.agent_tool_groups WHERE agent_id = $1 AND group_id = $2;
