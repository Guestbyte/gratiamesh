-- name: InsertResponseRecord :one
INSERT INTO gratia.response_records (
    public_id, user_id, agent_id, llm_id, conversation_id, model_public,
    status, input_json, output_json, usage_json, messages_after, expires_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12
)
RETURNING *;

-- name: GetResponseRecordByPublicID :one
SELECT * FROM gratia.response_records
WHERE public_id = $1 LIMIT 1;

-- name: GetResponseRecordByPublicIDForUser :one
SELECT * FROM gratia.response_records
WHERE public_id = $1 AND user_id = $2 LIMIT 1;

-- name: DeleteResponseRecordByPublicIDForUser :exec
DELETE FROM gratia.response_records
WHERE public_id = $1 AND user_id = $2;

-- name: GetLatestResponseRecordByPublicIDForUser :one
SELECT * FROM gratia.response_records
WHERE public_id = $1 AND user_id = $2 AND expires_at > now() LIMIT 1;
