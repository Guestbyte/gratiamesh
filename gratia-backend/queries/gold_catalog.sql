-- name: InsertDataProduct :one
INSERT INTO gratia.data_products (
    name, display_name, description, version, status, kind,
    owner_function, source_type, source_config, knowledge_id, pii_handling
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING *;

-- name: GetDataProductByID :one
SELECT * FROM gratia.data_products WHERE id = $1;

-- name: ListProductionDataProductsByKnowledge :many
SELECT * FROM gratia.data_products
WHERE knowledge_id = $1 AND status IN ('production', 'published')
ORDER BY name ASC;

-- name: UpsertGlossaryTerm :one
INSERT INTO gratia.glossary (
    term, definition, synonyms, context, knowledge_id, data_product_id,
    owner_function, status, approved_by, approved_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
ON CONFLICT (term) DO UPDATE SET
    definition = EXCLUDED.definition,
    synonyms = EXCLUDED.synonyms,
    context = COALESCE(EXCLUDED.context, gratia.glossary.context),
    knowledge_id = COALESCE(EXCLUDED.knowledge_id, gratia.glossary.knowledge_id),
    data_product_id = COALESCE(EXCLUDED.data_product_id, gratia.glossary.data_product_id),
    owner_function = COALESCE(EXCLUDED.owner_function, gratia.glossary.owner_function),
    status = EXCLUDED.status,
    approved_by = COALESCE(EXCLUDED.approved_by, gratia.glossary.approved_by),
    approved_at = COALESCE(EXCLUDED.approved_at, gratia.glossary.approved_at),
    updated_at = now()
RETURNING *;

-- name: GetGlossaryByID :one
SELECT * FROM gratia.glossary WHERE id = $1;

-- name: ListProductionGlossaryByKnowledge :many
SELECT * FROM gratia.glossary
WHERE knowledge_id = $1 AND status = 'production'
ORDER BY term ASC;

-- name: InsertPiiRegistry :one
INSERT INTO gratia.pii_registry (
    knowledge_id, data_product_id, column_name, pii_type,
    detected_by, confidence, handling
) VALUES (
    $1, $2, $3, $4, $5, $6, $7
)
RETURNING *;

-- name: GetPiiRegistryByID :one
SELECT * FROM gratia.pii_registry WHERE id = $1;

-- name: ListPiiRegistryByKnowledge :many
SELECT * FROM gratia.pii_registry
WHERE knowledge_id = $1
ORDER BY created_at DESC;

-- name: UpdateDiscoveryFindingPromoted :one
UPDATE gratia.discovery_findings
SET status = COALESCE(sqlc.narg('status'), status),
    owner_function = COALESCE(sqlc.narg('owner_function'), owner_function),
    pii_handling = COALESCE(sqlc.narg('pii_handling'), pii_handling),
    payload = COALESCE(sqlc.narg('payload')::jsonb, payload),
    promoted_to = COALESCE(sqlc.narg('promoted_to'), promoted_to),
    updated_at = now()
WHERE id = sqlc.arg('id') AND knowledge_id = sqlc.arg('knowledge_id')
RETURNING *;
