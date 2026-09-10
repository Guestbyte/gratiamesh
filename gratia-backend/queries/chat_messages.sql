-- name: InsertChatMessage :one
INSERT INTO gratia.chat_messages (session_id, ord, role, content, tool_calls, tool_call_id, tokens_in, tokens_out)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: UpdateChatMessageTelemetry :exec
UPDATE gratia.chat_messages
SET tokens_in = sqlc.narg('tokens_in'),
    tokens_out = sqlc.narg('tokens_out'),
    input_tokens = sqlc.narg('tokens_in'),
    output_tokens = sqlc.narg('tokens_out'),
    total_tokens = COALESCE(sqlc.narg('tokens_in'), 0) + COALESCE(sqlc.narg('tokens_out'), 0),
    metadata = COALESCE(metadata, '{}'::jsonb) || sqlc.arg('metadata')::jsonb
WHERE id = sqlc.arg('id');

-- name: InsertChatMessageWithMetadata :one
INSERT INTO gratia.chat_messages (session_id, ord, role, content, tool_calls, tool_call_id, tokens_in, tokens_out,
    reasoning_content, input_tokens, output_tokens, total_tokens, knowledge_refs, model_used, agent_used)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: GetChatMessageByID :one
SELECT * FROM gratia.chat_messages WHERE id = $1;

-- name: GetChatMessagesBySession :many
SELECT * FROM gratia.chat_messages
WHERE session_id = $1
ORDER BY ord ASC
LIMIT $2 OFFSET $3;

-- name: DeleteChatMessagesBySession :exec
DELETE FROM gratia.chat_sessions WHERE id = $1;

-- name: DeleteChatMessagesAfterOrd :exec
DELETE FROM gratia.chat_messages WHERE session_id = $1 AND ord > $2;

-- name: UpdateChatMessageContent :one
UPDATE gratia.chat_messages
SET content = $3
WHERE id = $1 AND session_id = $2
RETURNING *;

-- name: ListChatMessages :many
SELECT * FROM gratia.chat_messages
WHERE session_id = $1
ORDER BY ord ASC
LIMIT $2 OFFSET $3;

-- name: ListChatMessagesForModel :many
-- Latest N messages in chronological order (sliding window for the LLM).
SELECT * FROM (
  SELECT * FROM gratia.chat_messages
  WHERE session_id = $1
  ORDER BY ord DESC
  LIMIT $2
) AS recent
ORDER BY ord ASC;

-- name: GetLastOrdForSession :one
SELECT COALESCE(MAX(ord), 0) FROM gratia.chat_messages WHERE session_id = $1;

-- name: CountChatMessagesBySession :one
SELECT COUNT(*) FROM gratia.chat_messages WHERE session_id = $1;

-- name: CountChatMessages :one
SELECT COUNT(*)::bigint FROM gratia.chat_messages;
