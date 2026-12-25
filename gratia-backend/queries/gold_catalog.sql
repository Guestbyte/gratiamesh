-- name: InsertDataProduct :one
INSERT INTO gratia.data_products (
    name, display_name, description, version, status, kind,
    owner_function, source_type, source_config, knowledge_id, pii_handling,
    quality_rules, product_key
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, sqlc.narg('product_key')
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

-- name: ListProductionGlossary :many
SELECT * FROM gratia.glossary
WHERE status = 'production'
ORDER BY term ASC;

-- name: ListGlossaryByIDs :many
SELECT * FROM gratia.glossary
WHERE id = ANY($1::uuid[]) AND status = 'production'
ORDER BY term ASC;

-- name: LookupGlossaryTerm :many
-- Case-insensitive match on term or any synonym, scoped to production rows
-- (optionally restricted to a set of glossary IDs bound to the agent).
SELECT * FROM gratia.glossary
WHERE status = 'production'
  AND (
    sqlc.narg('ids')::uuid[] IS NULL
    OR id = ANY(sqlc.narg('ids')::uuid[])
  )
  AND (
    lower(term) = lower(sqlc.arg('term'))
    OR EXISTS (
      SELECT 1 FROM unnest(synonyms) AS s
      WHERE lower(s) = lower(sqlc.arg('term'))
    )
  )
ORDER BY term ASC
LIMIT 20;

-- name: ListDataProductsByIDs :many
SELECT * FROM gratia.data_products
WHERE id = ANY($1::uuid[])
  AND status IN ('production', 'published')
ORDER BY name ASC;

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

-- name: ListDataProductsByKnowledge :many
SELECT * FROM gratia.data_products
WHERE (sqlc.narg('knowledge_id')::uuid IS NULL OR knowledge_id = sqlc.narg('knowledge_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
ORDER BY name ASC;

-- name: ListAllDataProducts :many
SELECT * FROM gratia.data_products
ORDER BY name ASC;

-- name: ListDataProductsFiltered :many
SELECT * FROM gratia.data_products
WHERE (sqlc.narg('knowledge_id')::uuid IS NULL OR knowledge_id = sqlc.narg('knowledge_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (
    sqlc.narg('has_pending')::boolean IS NULL
    OR sqlc.narg('has_pending')::boolean = false
    OR (jsonb_typeof(pending_fields) = 'array' AND jsonb_array_length(pending_fields) > 0)
  )
ORDER BY name ASC;

-- name: UpdateDataProductProductKey :one
UPDATE gratia.data_products
SET product_key = sqlc.narg('product_key'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateDataProductPendingFields :one
UPDATE gratia.data_products
SET pending_fields = sqlc.arg('pending_fields')::jsonb,
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: GetDataProductByKnowledgeProductKey :one
SELECT * FROM gratia.data_products
WHERE knowledge_id = sqlc.arg('knowledge_id')
  AND product_key = sqlc.arg('product_key')
LIMIT 1;

-- name: UpdateDataProductQuality :one
UPDATE gratia.data_products
SET quality_rules = COALESCE(sqlc.narg('quality_rules')::jsonb, quality_rules),
    last_checked_at = COALESCE(sqlc.narg('last_checked_at'), last_checked_at),
    validation_status = COALESCE(sqlc.narg('validation_status'), validation_status),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateDataProductStatus :one
-- Do NOT use this to move to production/published — that path must run
-- CertifyGate (handlers.CertifyDataProduct). See RefuseBlindProduction.
UPDATE gratia.data_products
SET status = $2,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateDataProductMetricContract :one
UPDATE gratia.data_products
SET formula = COALESCE(sqlc.narg('formula'), formula),
    grain = COALESCE(sqlc.narg('grain'), grain),
    anchors = COALESCE(sqlc.narg('anchors')::jsonb, anchors),
    owner_function = COALESCE(sqlc.narg('owner_function'), owner_function),
    records_enabled = CASE WHEN kind = 'metric' THEN false ELSE records_enabled END,
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: CountProductionGlossaryByDataProduct :one
SELECT count(*)::bigint AS count
FROM gratia.glossary
WHERE data_product_id = $1 AND status = 'production';

-- name: UpdateDataProductCertify :one
UPDATE gratia.data_products
SET status = $2,
    validation_status = $3,
    last_checked_at = now(),
    owner_function = COALESCE($4, owner_function),
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateDataProductContractOps :one
UPDATE gratia.data_products
SET consumption_policy = COALESCE(sqlc.narg('consumption_policy'), consumption_policy),
    fail_closed = COALESCE(sqlc.narg('fail_closed'), fail_closed),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateDataProductLastMaterialize :exec
UPDATE gratia.data_products SET last_materialize = $2 WHERE id = $1;

-- name: ListAgentsByDataProduct :many
SELECT id, name, enabled FROM gratia.agents
WHERE $1::uuid = ANY(data_product_ids)
ORDER BY name;

-- name: InsertDataLineage :one
INSERT INTO gratia.data_lineage (
    data_product_id, source_type, source_id, source_name, transform
) VALUES (
    $1, $2, $3, $4, $5
)
RETURNING *;

-- name: ListDataLineageByDataProduct :many
SELECT * FROM gratia.data_lineage
WHERE data_product_id = $1
ORDER BY created_at DESC;

-- name: ListDataLineageByKnowledge :many
SELECT dl.*
FROM gratia.data_lineage dl
JOIN gratia.data_products dp ON dp.id = dl.data_product_id
WHERE dp.knowledge_id = $1
ORDER BY dl.created_at DESC;

-- name: ListGlossaryFiltered :many
SELECT * FROM gratia.glossary
WHERE (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
  AND (sqlc.narg('knowledge_id')::uuid IS NULL OR knowledge_id = sqlc.narg('knowledge_id'))
ORDER BY term ASC;

-- name: InsertGlossaryTerm :one
INSERT INTO gratia.glossary (
    term, definition, synonyms, context, knowledge_id, data_product_id,
    owner_function, status, approved_by, approved_at
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10
)
RETURNING *;

-- name: UpdateGlossaryTerm :one
UPDATE gratia.glossary
SET term = COALESCE(sqlc.narg('term'), term),
    definition = COALESCE(sqlc.narg('definition'), definition),
    synonyms = COALESCE(sqlc.narg('synonyms'), synonyms),
    context = CASE WHEN sqlc.arg('clear_context')::boolean THEN NULL ELSE COALESCE(sqlc.narg('context'), context) END,
    knowledge_id = CASE WHEN sqlc.arg('clear_knowledge')::boolean THEN NULL ELSE COALESCE(sqlc.narg('knowledge_id'), knowledge_id) END,
    data_product_id = CASE WHEN sqlc.arg('clear_data_product')::boolean THEN NULL ELSE COALESCE(sqlc.narg('data_product_id'), data_product_id) END,
    owner_function = CASE WHEN sqlc.arg('clear_owner_function')::boolean THEN NULL ELSE COALESCE(sqlc.narg('owner_function'), owner_function) END,
    status = COALESCE(sqlc.narg('status'), status),
    approved_by = COALESCE(sqlc.narg('approved_by'), approved_by),
    approved_at = COALESCE(sqlc.narg('approved_at'), approved_at),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: DeleteGlossaryTerm :execrows
DELETE FROM gratia.glossary WHERE id = $1;

-- name: ListAgentsByGlossary :many
SELECT id, name, enabled FROM gratia.agents
WHERE $1::uuid = ANY(glossary_ids)
   OR (draft_config IS NOT NULL AND draft_config->'glossary_ids' ? $1::uuid::text)
ORDER BY name;
