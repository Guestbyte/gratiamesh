-- name: CreateKnowledgeDocument :one
INSERT INTO gratia.knowledge_documents (
    knowledge_id, file_name, content_type, file_size, storage_key, extracted_text, status, source_uri
) VALUES (
    sqlc.arg('knowledge_id'),
    sqlc.arg('file_name'),
    sqlc.arg('content_type'),
    sqlc.arg('file_size'),
    sqlc.arg('storage_key'),
    sqlc.arg('extracted_text'),
    sqlc.arg('status'),
    sqlc.arg('source_uri')
)
RETURNING *;

-- name: GetKnowledgeDocumentByID :one
SELECT * FROM gratia.knowledge_documents WHERE id = $1;

-- name: GetKnowledgeDocumentBySourceURI :one
SELECT * FROM gratia.knowledge_documents
WHERE knowledge_id = $1 AND source_uri = $2;

-- name: ListKnowledgeDocuments :many
SELECT * FROM gratia.knowledge_documents
WHERE knowledge_id = $1
ORDER BY created_at DESC;

-- name: UpdateKnowledgeDocument :one
UPDATE gratia.knowledge_documents
SET file_name = $2,
    content_type = $3,
    file_size = $4,
    storage_key = $5,
    extracted_text = $6,
    status = $7,
    last_error = $8,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateKnowledgeDocumentStatus :exec
UPDATE gratia.knowledge_documents SET status = $2, updated_at = now() WHERE id = $1;

-- name: ClearKnowledgeDocumentLastError :exec
UPDATE gratia.knowledge_documents
SET status = $2, last_error = NULL, updated_at = now()
WHERE id = $1;

-- name: UpdateKnowledgeDocumentError :exec
UPDATE gratia.knowledge_documents
SET status = 'error', error_count = error_count + 1, last_error = $2, updated_at = now()
WHERE id = $1;

-- name: ResetKnowledgeDocumentForIngest :exec
UPDATE gratia.knowledge_documents
SET status = 'pending',
    last_error = NULL,
    extracted_text = CASE WHEN sqlc.arg('clear_extracted')::boolean THEN NULL ELSE extracted_text END,
    updated_at = now()
WHERE id = sqlc.arg('id');

-- name: DeleteKnowledgeDocument :one
DELETE FROM gratia.knowledge_documents WHERE id = $1 RETURNING storage_key;

-- name: CountKnowledgeDocuments :one
SELECT COUNT(*)::bigint FROM gratia.knowledge_documents WHERE knowledge_id = $1;

-- name: CountKnowledgeDocumentsByStatus :many
SELECT status, COUNT(*)::bigint AS count
FROM gratia.knowledge_documents
WHERE knowledge_id = $1
GROUP BY status;

-- name: ListKnowledgeDocumentsWithSourceURI :many
SELECT * FROM gratia.knowledge_documents
WHERE knowledge_id = $1
  AND source_uri IS NOT NULL AND source_uri <> '';
