-- name: InsertChatMessage :one
INSERT INTO gratia.chat_messages (session_id, ord, role, content, tool_calls, tool_call_id, tokens_in, tokens_out)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: GetChatMessageByID :one
SELECT * FROM gratia.chat_messages WHERE id = $1;

-- name: ListChatMessages :many
SELECT * FROM gratia.chat_messages
WHERE session_id = $1
ORDER BY ord ASC
LIMIT $2 OFFSET $3;

-- name: GetLastOrdForSession :one
SELECT COALESCE(MAX(ord), 0) FROM gratia.chat_messages WHERE session_id = $1;

-- name: CountChatMessagesBySession :one
SELECT COUNT(*) FROM gratia.chat_messages WHERE session_id = $1;

-- name: CountChatMessages :one
SELECT COUNT(*)::bigint FROM gratia.chat_messages;
