-- name: CreateAgentChannel :one
INSERT INTO gratia.agent_channels (
    agent_id, kind, name, enabled, key_hash, key_prefix, allowed_origins, welcome_message, created_by
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9
)
RETURNING *;

-- name: GetAgentChannelByID :one
SELECT * FROM gratia.agent_channels WHERE id = $1;

-- name: ListAgentChannelsByAgent :many
SELECT * FROM gratia.agent_channels
WHERE agent_id = $1
ORDER BY created_at DESC;

-- name: UpdateAgentChannel :one
UPDATE gratia.agent_channels
SET
    name = $2,
    enabled = $3,
    allowed_origins = $4,
    welcome_message = $5,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetAgentChannelKey :one
UPDATE gratia.agent_channels
SET
    key_hash = $2,
    key_prefix = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: TouchAgentChannelUsed :exec
UPDATE gratia.agent_channels
SET last_used_at = now()
WHERE id = $1;

-- name: DeleteAgentChannel :exec
DELETE FROM gratia.agent_channels WHERE id = $1;

-- name: GetAgentChannelByAPIKeyHash :one
SELECT * FROM gratia.agent_channels
WHERE kind = 'api' AND key_hash = $1 AND enabled = true
LIMIT 1;

-- name: CountAgentChannels :one
SELECT
    COUNT(*)::bigint AS total,
    COUNT(*) FILTER (WHERE enabled)::bigint AS enabled,
    COUNT(*) FILTER (WHERE kind = 'api')::bigint AS api_total,
    COUNT(*) FILTER (WHERE kind = 'api' AND enabled)::bigint AS api_enabled,
    COUNT(*) FILTER (WHERE kind = 'web_embed')::bigint AS embed_total,
    COUNT(*) FILTER (WHERE kind = 'web_embed' AND enabled)::bigint AS embed_enabled
FROM gratia.agent_channels;
