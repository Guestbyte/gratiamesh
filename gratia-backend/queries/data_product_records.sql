-- name: UpdateDataProductAttributeSchema :one
UPDATE gratia.data_products
SET attribute_schema = $2,
    records_enabled = COALESCE(sqlc.narg('records_enabled'), records_enabled),
    version = COALESCE(sqlc.narg('version'), version),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateDataProductRecordsRelation :one
UPDATE gratia.data_products
SET records_relation = $2,
    attribute_schema = COALESCE(sqlc.narg('attribute_schema')::jsonb, attribute_schema),
    version = COALESCE(sqlc.narg('version'), version),
    status = COALESCE(sqlc.narg('status'), status),
    validation_status = COALESCE(sqlc.narg('validation_status'), validation_status),
    last_checked_at = now(),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpsertKnowledgeDataProductLink :one
INSERT INTO gratia.knowledge_data_products (knowledge_id, data_product_id, materialize_on_reindex, extract_config)
VALUES ($1, $2, $3, COALESCE(sqlc.narg('extract_config')::jsonb, '{}'::jsonb))
ON CONFLICT (knowledge_id, data_product_id) DO UPDATE SET
    materialize_on_reindex = EXCLUDED.materialize_on_reindex,
    extract_config = COALESCE(sqlc.narg('extract_config')::jsonb, gratia.knowledge_data_products.extract_config)
RETURNING *;

-- name: DeleteKnowledgeDataProductLink :exec
DELETE FROM gratia.knowledge_data_products
WHERE knowledge_id = $1 AND data_product_id = $2;

-- name: ListKnowledgeDataProductLinks :many
SELECT knowledge_id, data_product_id, materialize_on_reindex, created_at, extract_config
FROM gratia.knowledge_data_products
WHERE knowledge_id = $1
ORDER BY created_at ASC;

-- name: ListDataProductKnowledgeLinks :many
SELECT knowledge_id, data_product_id, materialize_on_reindex, created_at, extract_config
FROM gratia.knowledge_data_products
WHERE data_product_id = $1
ORDER BY created_at ASC;

-- name: ListMaterializeLinksForKnowledge :many
SELECT kdp.knowledge_id, kdp.data_product_id, kdp.materialize_on_reindex, kdp.created_at, kdp.extract_config
FROM gratia.knowledge_data_products kdp
JOIN gratia.data_products dp ON dp.id = kdp.data_product_id
WHERE kdp.knowledge_id = $1
  AND kdp.materialize_on_reindex = true
  AND dp.records_enabled = true
  AND dp.records_relation IS NOT NULL
  AND dp.status IN ('production', 'published');

-- name: UpdateGlossaryPublish :one
UPDATE gratia.glossary
SET status = $2,
    definition = COALESCE(sqlc.narg('definition'), definition),
    synonyms = COALESCE(sqlc.narg('synonyms'), synonyms),
    owner_function = COALESCE(sqlc.narg('owner_function'), owner_function),
    context = COALESCE(sqlc.narg('context'), context),
    data_product_id = COALESCE(sqlc.narg('data_product_id'), data_product_id),
    approved_by = COALESCE(sqlc.narg('approved_by'), approved_by),
    approved_at = COALESCE(sqlc.narg('approved_at'), approved_at),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ListGlossaryByKnowledgeAnyStatus :many
SELECT * FROM gratia.glossary
WHERE knowledge_id = $1
ORDER BY
  CASE status WHEN 'in_review' THEN 0 WHEN 'draft' THEN 1 WHEN 'production' THEN 2 ELSE 3 END,
  term ASC;
