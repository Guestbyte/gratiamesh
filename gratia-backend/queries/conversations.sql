-- name: InsertConversation :one
INSERT INTO gratia.conversations (public_id, user_id, agent_id, metadata)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: GetConversationByPublicIDForUser :one
SELECT * FROM gratia.conversations
WHERE public_id = $1 AND user_id = $2 LIMIT 1;

-- name: DeleteConversationByPublicIDForUser :exec
DELETE FROM gratia.conversations
WHERE public_id = $1 AND user_id = $2;

-- name: TouchConversationUpdatedAt :exec
UPDATE gratia.conversations SET updated_at = now() WHERE id = $1;

-- name: InsertConversationItem :one
INSERT INTO gratia.conversation_items (conversation_id, item_json, response_id, seq)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: ListConversationItems :many
SELECT * FROM gratia.conversation_items
WHERE conversation_id = $1
ORDER BY seq ASC;

-- name: NextConversationItemSeq :one
SELECT COALESCE(MAX(seq), 0)::int + 1 AS next_seq
FROM gratia.conversation_items
WHERE conversation_id = $1;
