-- name: ListChunksByKnowledgeID :many
SELECT * FROM gratia.knowledge_chunks
WHERE knowledge_id = $1
ORDER BY ord ASC;
