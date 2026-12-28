-- name: CreateAgent :one
INSERT INTO gratia.agents (indicator, name, agent_type, llm_id, description, system_prompt, temperature, enabled, avatar_url, knowledge_ids, chat_memory_limit, orchestration_config, token_quota, run_budget, require_rag_citation, reasoning_effort, context_policy, stream_responses, show_execution_steps)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, COALESCE(sqlc.narg('orchestration_config')::jsonb, '{}'::jsonb), sqlc.narg('token_quota'), sqlc.narg('run_budget'), sqlc.arg('require_rag_citation'), sqlc.narg('reasoning_effort'), sqlc.narg('context_policy'), COALESCE(sqlc.narg('stream_responses')::boolean, true), COALESCE(sqlc.narg('show_execution_steps')::boolean, true))
RETURNING *;

-- name: GetAgentByID :one
SELECT * FROM gratia.agents WHERE id = $1;

-- name: GetAgentByIndicator :one
SELECT * FROM gratia.agents WHERE indicator = $1;

-- name: GetAgentByName :one
SELECT * FROM gratia.agents WHERE name = $1 LIMIT 1;

-- name: ListAgents :many
SELECT * FROM gratia.agents ORDER BY created_at DESC LIMIT $1 OFFSET $2;

-- name: UpdateAgent :one
UPDATE gratia.agents
SET name = $2, agent_type = $3, llm_id = $4, description = $5, system_prompt = $6, temperature = $7, enabled = $8, avatar_url = $9, knowledge_ids = $10, chat_memory_limit = $11, orchestration_config = COALESCE(sqlc.narg('orchestration_config')::jsonb, orchestration_config), token_quota = sqlc.narg('token_quota'), run_budget = sqlc.narg('run_budget'), require_rag_citation = COALESCE(sqlc.narg('require_rag_citation'), require_rag_citation), reasoning_effort = sqlc.narg('reasoning_effort'), context_policy = COALESCE(sqlc.narg('context_policy')::jsonb, context_policy), stream_responses = COALESCE(sqlc.narg('stream_responses'), stream_responses), show_execution_steps = COALESCE(sqlc.narg('show_execution_steps'), show_execution_steps), updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteAgent :exec
DELETE FROM gratia.agents WHERE id = $1;

-- name: CountAgents :one
SELECT COUNT(*) FROM gratia.agents;

-- name: CountAgentsByType :many
SELECT agent_type, COUNT(*) FROM gratia.agents GROUP BY agent_type;

-- name: UpdateAgentCatalogBindings :one
UPDATE gratia.agents
SET data_product_ids = COALESCE(sqlc.narg('data_product_ids'), data_product_ids),
    glossary_ids = COALESCE(sqlc.narg('glossary_ids'), glossary_ids),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateAgentSystemPrompt :one
UPDATE gratia.agents
SET system_prompt = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateAgentGovernance :exec
UPDATE gratia.agents
SET tool_hitl = sqlc.arg('tool_hitl')::jsonb,
    pii_policy = sqlc.arg('pii_policy'),
    tool_policy = sqlc.arg('tool_policy')::jsonb,
    updated_at = now()
WHERE id = sqlc.arg('id');

-- name: UpdateAgentOutputSchema :one
UPDATE gratia.agents
SET output_schema = sqlc.narg('output_schema')::jsonb,
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateAgentRequireLiteralQuotes :one
UPDATE gratia.agents
SET require_literal_quotes = sqlc.arg('require_literal_quotes')::boolean,
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;


-- name: SetAgentEnabled :one
UPDATE gratia.agents SET enabled = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetAgentCostCenter :one
UPDATE gratia.agents SET cost_center = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: SetAgentSandboxConfig :one
UPDATE gratia.agents SET sandbox_config = sqlc.arg('sandbox_config')::jsonb, updated_at = now() WHERE id = sqlc.arg('id') RETURNING *;
