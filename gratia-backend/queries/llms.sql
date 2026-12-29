-- name: CreateLLM :one
INSERT INTO gratia.llms (name, provider, model_name, base_url, enabled, max_input_tokens, max_output_tokens, temperature, extra, token_quota, reasoning_effort)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, sqlc.narg('token_quota'), sqlc.narg('reasoning_effort'))
RETURNING *;

-- name: GetLLMByID :one
SELECT * FROM gratia.llms WHERE id = $1;

-- name: GetLLMByName :one
SELECT * FROM gratia.llms WHERE name = $1;

-- name: GetLLMByModelName :one
SELECT * FROM gratia.llms WHERE model_name = $1 LIMIT 1;

-- name: ListLLMs :many
SELECT * FROM gratia.llms ORDER BY created_at DESC;

-- name: CountLLMs :one
SELECT COUNT(*)::bigint FROM gratia.llms;

-- name: CountLLMsByProvider :one
SELECT COUNT(*)::bigint FROM gratia.llms WHERE provider = $1;

-- name: UpdateLLMsProviderName :exec
UPDATE gratia.llms SET provider = $2, updated_at = now() WHERE provider = $1;

-- name: UpdateLLM :one
UPDATE gratia.llms
SET name = $2, provider = $3, model_name = $4, base_url = $5, enabled = $6,
    max_input_tokens = $7, max_output_tokens = $8, temperature = $9, extra = $10,
    token_quota = sqlc.narg('token_quota'), reasoning_effort = sqlc.narg('reasoning_effort'), updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteLLM :exec
WITH playground AS (
    DELETE FROM gratia.chat_sessions WHERE llm_id = $1 AND agent_id IS NULL
)
DELETE FROM gratia.llms WHERE gratia.llms.id = $1;

-- name: SetLLMEnabled :one
UPDATE gratia.llms SET enabled = $2, updated_at = now() WHERE id = $1 RETURNING *;

-- name: CountAgentsUsingLLM :one
SELECT COUNT(*) FROM gratia.agents WHERE llm_id = $1;

-- name: ListAgentsForLLM :many
SELECT id, indicator, name, agent_type, enabled FROM gratia.agents WHERE llm_id = $1;

-- name: CountKnowledgeUsingLLM :one
SELECT COUNT(*) FROM gratia.knowledge WHERE embedding_llm_id = $1;

-- name: ListKnowledgeForLLM :many
SELECT id, name FROM gratia.knowledge WHERE embedding_llm_id = $1;

-- name: CreateBifrostSyncState :one
INSERT INTO gratia.bifrost_sync_state (entity_type, entity_id, bifrost_name, sync_status, last_synced_at)
VALUES ($1, $2, $3, $4, now())
ON CONFLICT (entity_type, entity_id) DO UPDATE SET
    bifrost_name = EXCLUDED.bifrost_name,
    sync_status = EXCLUDED.sync_status,
    last_synced_at = EXCLUDED.last_synced_at,
    error_message = NULL
RETURNING *;

-- name: UpdateBifrostSyncState :exec
UPDATE gratia.bifrost_sync_state
SET sync_status = $3, error_message = $4, last_synced_at = now()
WHERE entity_type = $1 AND entity_id = $2;

-- name: GetBifrostSyncState :one
SELECT * FROM gratia.bifrost_sync_state WHERE entity_type = $1 AND entity_id = $2;

-- name: ListBifrostSyncStates :many
SELECT * FROM gratia.bifrost_sync_state WHERE sync_status = 'pending' ORDER BY last_synced_at;

-- name: ListBifrostSyncStatesByEntityType :many
SELECT * FROM gratia.bifrost_sync_state WHERE entity_type = $1 ORDER BY last_synced_at DESC NULLS LAST;
