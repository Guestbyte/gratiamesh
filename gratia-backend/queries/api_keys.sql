-- name: CreateAPIKey :one
INSERT INTO gratia.api_keys (user_id, key_hash, name, enabled)
VALUES ($1, $2, $3, true)
RETURNING *;

-- name: GetAPIKeyByHash :one
SELECT * FROM gratia.api_keys
WHERE key_hash = $1 AND enabled = true
LIMIT 1;

-- name: CountAPIKeysByUser :one
SELECT COUNT(*)::bigint FROM gratia.api_keys WHERE user_id = $1;

-- name: LastAPIKeyUsedAtByUser :one
SELECT MAX(last_used_at)::timestamptz FROM gratia.api_keys WHERE user_id = $1;

-- name: ListUsersWithoutAPIKeys :many
SELECT u.*
FROM gratia.users u
WHERE NOT EXISTS (
    SELECT 1 FROM gratia.api_keys k WHERE k.user_id = u.id
)
ORDER BY u.created_at;

-- name: DisableAPIKeysByUser :exec
UPDATE gratia.api_keys SET enabled = false WHERE user_id = $1 AND enabled = true;
