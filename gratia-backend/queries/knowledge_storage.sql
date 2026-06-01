-- name: ListKnowledgeDocumentStorageStats :many
SELECT
    knowledge_id,
    COALESCE(SUM(file_size), 0)::bigint AS source_bytes,
    COALESCE(SUM(octet_length(extracted_text)), 0)::bigint AS extracted_bytes
FROM gratia.knowledge_documents
WHERE knowledge_id = ANY($1::uuid[])
GROUP BY knowledge_id;

-- name: ListKnowledgeChunkStorageStats :many
SELECT
    knowledge_id,
    COALESCE(SUM(octet_length(content)), 0)::bigint AS chunks_bytes,
    COUNT(*)::bigint AS chunk_count
FROM gratia.knowledge_chunks
WHERE knowledge_id = ANY($1::uuid[])
GROUP BY knowledge_id;

-- name: ListKnowledgeEmbeddingStorageStats :many
SELECT
    kc.knowledge_id,
    COALESCE(SUM(pg_column_size(ce.embedding)), 0)::bigint AS embeddings_bytes,
    COUNT(*)::bigint AS embedding_count
FROM gratia.chunk_embeddings ce
INNER JOIN gratia.knowledge_chunks kc ON kc.id = ce.chunk_id
WHERE kc.knowledge_id = ANY($1::uuid[])
GROUP BY kc.knowledge_id;
