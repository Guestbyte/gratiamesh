-- name: CreateKnowledge :one
INSERT INTO gratia.knowledge (name, description, content_type, file_name, file_size, source_type, s3_prefix, s3_bucket)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: CreateKnowledgeCollection :one
INSERT INTO gratia.knowledge (name, description, source_type, s3_prefix, s3_bucket, embedding_llm_id, status)
VALUES ($1, $2, $3, $4, $5, $6, 'pending')
RETURNING *;

-- name: GetKnowledgeByID :one
SELECT * FROM gratia.knowledge WHERE id = $1;

-- name: ListKnowledge :many
SELECT * FROM gratia.knowledge ORDER BY created_at DESC LIMIT $1 OFFSET $2;

-- name: UpdateKnowledge :one
UPDATE gratia.knowledge
SET name = $2, description = $3, status = $4, extracted_text = $5, metadata = $6, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateKnowledgeCollection :one
UPDATE gratia.knowledge
SET name = $2, description = $3, source_type = $4, s3_prefix = $5, s3_bucket = $6, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateKnowledgeStatus :exec
UPDATE gratia.knowledge SET status = $2, updated_at = now() WHERE id = $1;

-- name: UpdateKnowledgeError :exec
UPDATE gratia.knowledge
SET status = 'error', error_count = error_count + 1, last_error = $2, updated_at = now()
WHERE id = $1;

-- name: DeleteKnowledge :one
DELETE FROM gratia.knowledge WHERE id = $1 RETURNING storage_key;

-- name: CountKnowledge :one
SELECT COUNT(*) FROM gratia.knowledge;

-- name: CountKnowledgeByStatus :many
SELECT status, COUNT(*) FROM gratia.knowledge GROUP BY status;
