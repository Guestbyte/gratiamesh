-- name: CreateAgent :one
INSERT INTO gratia.agents (indicator, name, agent_type, llm_id, description, system_prompt, temperature, enabled, avatar_url, knowledge_ids, chat_memory_limit, orchestration_config, token_quota)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, COALESCE(sqlc.narg('orchestration_config')::jsonb, '{}'::jsonb), sqlc.narg('token_quota'))
RETURNING *;

-- name: GetAgentByID :one
SELECT * FROM gratia.agents WHERE id = $1;

-- name: GetAgentByIndicator :one
SELECT * FROM gratia.agents WHERE indicator = $1;

-- name: ListAgents :many
SELECT * FROM gratia.agents ORDER BY created_at DESC LIMIT $1 OFFSET $2;

-- name: UpdateAgent :one
UPDATE gratia.agents
SET name = $2, agent_type = $3, llm_id = $4, description = $5, system_prompt = $6, temperature = $7, enabled = $8, avatar_url = $9, knowledge_ids = $10, chat_memory_limit = $11, orchestration_config = COALESCE(sqlc.narg('orchestration_config')::jsonb, orchestration_config), token_quota = sqlc.narg('token_quota'), updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteAgent :exec
DELETE FROM gratia.agents WHERE id = $1;

-- name: CountAgents :one
SELECT COUNT(*) FROM gratia.agents;

-- name: CountAgentsByType :many
SELECT agent_type, COUNT(*) FROM gratia.agents GROUP BY agent_type;

-- name: CountAgentsByKnowledgeID :one
SELECT COUNT(*) FROM gratia.agents WHERE $1::uuid = ANY(knowledge_ids);
