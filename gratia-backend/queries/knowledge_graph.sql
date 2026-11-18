-- name: CreateGraphKnowledgeCollection :one
INSERT INTO gratia.knowledge (
    name, slug, description, source_type, status, graph_config, graph_write_enabled
)
VALUES ($1, $2, $3, 'graph', 'ready', COALESCE(sqlc.arg('graph_config')::jsonb, '{}'), false)
RETURNING *;

-- name: UpdateGraphKnowledgeSettings :one
UPDATE gratia.knowledge
SET name = sqlc.arg('name'),
    slug = COALESCE(NULLIF(sqlc.narg('slug')::text, ''), slug),
    description = sqlc.arg('description'),
    graph_write_enabled = sqlc.arg('graph_write_enabled'),
    graph_config = sqlc.arg('graph_config'),
    updated_at = now()
WHERE id = sqlc.arg('id') AND source_type = 'graph'
RETURNING *;

-- name: ListKnowledgeSourceTypesByIDs :many
SELECT id, source_type FROM gratia.knowledge WHERE id = ANY(sqlc.arg('ids')::uuid[]);

-- name: CountGraphNodes :one
SELECT COUNT(*)::bigint FROM gratia.knowledge_graph_nodes WHERE knowledge_id = $1;

-- name: CountGraphEdges :one
SELECT COUNT(*)::bigint FROM gratia.knowledge_graph_edges WHERE knowledge_id = $1;

-- name: InsertGraphNode :one
INSERT INTO gratia.knowledge_graph_nodes (
    knowledge_id, label, name, properties, source_agent_id, source_run_id
)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: UpsertGraphNode :one
-- Idempotent add for GraphRAG extraction (parallel chunks share entity names).
-- On conflict keep the existing row; touch updated_at so RETURNING always yields a row.
INSERT INTO gratia.knowledge_graph_nodes (
    knowledge_id, label, name, properties, source_agent_id, source_run_id
)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (knowledge_id, name) DO UPDATE SET
    updated_at = now()
RETURNING *;

-- name: GetGraphNodeByID :one
SELECT * FROM gratia.knowledge_graph_nodes
WHERE id = $1 AND knowledge_id = $2;

-- name: GetGraphNodeByName :one
SELECT * FROM gratia.knowledge_graph_nodes
WHERE knowledge_id = $1 AND name = $2;

-- name: UpdateGraphNode :one
UPDATE gratia.knowledge_graph_nodes
SET label = $3,
    name = $4,
    properties = $5,
    version = version + 1,
    updated_at = now()
WHERE id = $1 AND knowledge_id = $2 AND version = $6
RETURNING *;

-- name: DeleteGraphNode :exec
DELETE FROM gratia.knowledge_graph_nodes WHERE id = $1 AND knowledge_id = $2;

-- name: InsertGraphEdge :one
INSERT INTO gratia.knowledge_graph_edges (
    knowledge_id, source_node_id, target_node_id, rel_type, properties, weight,
    source_agent_id, source_run_id
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING *;

-- name: DeleteGraphEdge :exec
DELETE FROM gratia.knowledge_graph_edges WHERE id = $1 AND knowledge_id = $2;

-- name: ListGraphNodes :many
SELECT * FROM gratia.knowledge_graph_nodes
WHERE knowledge_id = $1
ORDER BY name ASC
LIMIT $2 OFFSET $3;

-- name: ListGraphEdges :many
SELECT * FROM gratia.knowledge_graph_edges
WHERE knowledge_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: InsertGraphMutation :one
INSERT INTO gratia.knowledge_graph_mutations (
    knowledge_id, agent_id, run_id, idempotency_key, ops, status
)
VALUES ($1, $2, $3, $4, $5, 'pending')
RETURNING *;

-- name: GetGraphMutationByID :one
SELECT * FROM gratia.knowledge_graph_mutations
WHERE id = $1 AND knowledge_id = $2;

-- name: GetGraphMutationByIdempotencyKey :one
SELECT * FROM gratia.knowledge_graph_mutations WHERE idempotency_key = $1;

-- name: UpdateGraphMutationStatus :exec
UPDATE gratia.knowledge_graph_mutations
SET status = $2,
    error = $3,
    applied_at = CASE WHEN $2 IN ('applied', 'failed') THEN now() ELSE applied_at END,
    background_job_id = COALESCE(sqlc.narg('background_job_id')::uuid, background_job_id)
WHERE id = $1;

-- name: ListGraphMutations :many
SELECT * FROM gratia.knowledge_graph_mutations
WHERE knowledge_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: UpdateKnowledgeGraphConfig :one
UPDATE gratia.knowledge
SET graph_config = sqlc.arg('graph_config'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateKnowledgeEmbeddingLLM :one
UPDATE gratia.knowledge
SET embedding_llm_id = sqlc.arg('embedding_llm_id'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: ListGraphNodesForRender :many
SELECT id, knowledge_id, label, name, properties
FROM gratia.knowledge_graph_nodes
WHERE knowledge_id = $1
ORDER BY created_at ASC
LIMIT $2;

-- name: ListGraphEdgesForRender :many
SELECT id, knowledge_id, source_node_id, target_node_id, rel_type, properties, weight
FROM gratia.knowledge_graph_edges
WHERE knowledge_id = $1;

-- name: ListGraphKnowledgeIDsLinkedTo :many
SELECT DISTINCT k.id
FROM gratia.knowledge k
INNER JOIN gratia.agents a ON k.id = ANY(a.knowledge_ids)
WHERE k.source_type = 'graph'
  AND sqlc.arg('source_id')::uuid = ANY(a.knowledge_ids);

-- name: InsertGraphChunkLink :exec
INSERT INTO gratia.knowledge_graph_chunk_links (knowledge_id, chunk_id, entity_name, entity_label)
VALUES ($1, $2, $3, $4)
ON CONFLICT (knowledge_id, chunk_id, entity_name, entity_label) DO NOTHING;
