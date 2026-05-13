-- name: GetChunkByID :one
SELECT * FROM gratia.knowledge_chunks WHERE id = $1;

-- name: CreateChunk :one
INSERT INTO gratia.knowledge_chunks (knowledge_id, ord, content, char_count)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: DeleteChunksByKnowledgeID :exec
DELETE FROM gratia.knowledge_chunks WHERE knowledge_id = $1;

-- name: CountChunksByKnowledge :many
SELECT knowledge_id, COUNT(*) FROM gratia.knowledge_chunks GROUP BY knowledge_id;

-- name: GetEmbeddingByChunkAndModel :one
SELECT * FROM gratia.chunk_embeddings WHERE chunk_id = $1 AND embedding_model = $2;

-- name: CreateEmbedding :one
INSERT INTO gratia.chunk_embeddings (chunk_id, embedding_model, embedding_dim, embedding)
VALUES ($1, $2, $3, $4)
RETURNING *;

-- name: DeleteEmbeddingsByKnowledgeID :exec
DELETE FROM gratia.chunk_embeddings ce
USING gratia.knowledge_chunks kc
WHERE ce.chunk_id = kc.id AND kc.knowledge_id = $1;
