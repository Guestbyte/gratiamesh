-- name: ListAgentMemories :many
SELECT * FROM gratia.agent_memories ORDER BY name;

-- name: GetAgentMemoryByID :one
SELECT * FROM gratia.agent_memories WHERE id = $1;

-- name: GetAgentMemoryBySlug :one
SELECT * FROM gratia.agent_memories WHERE slug = $1;

-- name: CreateAgentMemory :one
INSERT INTO gratia.agent_memories (slug, name, description, write_budget_per_run, backend_project)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: UpdateAgentMemory :one
UPDATE gratia.agent_memories
SET name = $2,
    description = $3,
    write_budget_per_run = $4,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateAgentMemoryProvision :one
UPDATE gratia.agent_memories
SET status = $2,
    backend_project = $3,
    last_error = $4,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteAgentMemory :exec
DELETE FROM gratia.agent_memories WHERE id = $1;

-- name: ListAgentMemoryMembers :many
SELECT m.*, a.name AS agent_name, a.indicator AS agent_indicator
FROM gratia.agent_memory_members m
JOIN gratia.agents a ON a.id = m.agent_id
WHERE m.memory_id = $1
ORDER BY a.name;

-- name: DeleteAgentMemoryMembers :exec
DELETE FROM gratia.agent_memory_members WHERE memory_id = $1;

-- name: UpsertAgentMemoryMember :exec
INSERT INTO gratia.agent_memory_members (memory_id, agent_id, access)
VALUES ($1, $2, $3)
ON CONFLICT (memory_id, agent_id) DO UPDATE SET access = EXCLUDED.access;

-- name: ListMemoriesForAgent :many
SELECT m.*, mem.slug, mem.name, mem.description, mem.write_budget_per_run, mem.status AS memory_status, mem.backend_workspace, mem.backend_project
FROM gratia.agent_memory_members m
JOIN gratia.agent_memories mem ON mem.id = m.memory_id
WHERE m.agent_id = $1 AND mem.status = 'ready'
ORDER BY mem.name;

-- name: CountAgentMemoriesByStatus :many
SELECT status, count(*)::bigint AS count
FROM gratia.agent_memories
GROUP BY status;

-- name: GetAgentMemoryCredential :one
SELECT * FROM gratia.agent_memory_credentials WHERE agent_id = $1;

-- name: UpsertAgentMemoryCredential :one
INSERT INTO gratia.agent_memory_credentials (agent_id, principal, api_key_enc, status, last_error, rotated_at)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (agent_id) DO UPDATE SET
    principal = EXCLUDED.principal,
    api_key_enc = EXCLUDED.api_key_enc,
    status = EXCLUDED.status,
    last_error = EXCLUDED.last_error,
    rotated_at = EXCLUDED.rotated_at,
    updated_at = now()
RETURNING *;

-- name: GetMemoryConfig :one
SELECT memory_config FROM gratia.app_settings LIMIT 1;

-- name: UpdateMemoryConfig :exec
UPDATE gratia.app_settings SET memory_config = $1::jsonb, updated_at = now();

-- name: ListAgentMemoryMembershipsForAgent :many
SELECT m.memory_id, m.agent_id, m.access, m.created_at, mem.slug, mem.name, mem.status AS memory_status
FROM gratia.agent_memory_members m
JOIN gratia.agent_memories mem ON mem.id = m.memory_id
WHERE m.agent_id = $1
ORDER BY mem.name;

-- name: DeleteAgentMemoryMembersForAgent :exec
DELETE FROM gratia.agent_memory_members WHERE agent_id = $1;
