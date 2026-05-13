-- name: CreateChatSession :one
INSERT INTO gratia.chat_sessions (user_id, agent_id, title)
VALUES ($1, $2, $3)
RETURNING *;

-- name: GetChatSessionByID :one
SELECT * FROM gratia.chat_sessions WHERE id = $1;

-- name: ListChatSessions :many
SELECT * FROM gratia.chat_sessions
WHERE user_id = $1
ORDER BY last_active_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateChatSessionTitle :exec
UPDATE gratia.chat_sessions SET title = $2, updated_at = now() WHERE id = $1;

-- name: UpdateChatSessionActivity :exec
UPDATE gratia.chat_sessions SET last_active_at = now(), message_count = $2 WHERE id = $1;

-- name: DeleteChatSession :exec
DELETE FROM gratia.chat_sessions WHERE id = $1;

-- name: CountChatSessionsByUser :one
SELECT COUNT(*) FROM gratia.chat_sessions WHERE user_id = $1;
