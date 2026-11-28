-- name: UpdateKnowledgeDIFlags :one
UPDATE gratia.knowledge
SET di_enabled = sqlc.arg('di_enabled'),
    di_auto_create_dp = sqlc.arg('di_auto_create_dp'),
    di_schema_drift_on_sync = sqlc.arg('di_schema_drift_on_sync'),
    di_llm_id = sqlc.narg('di_llm_id'),
    di_llm_probed = CASE
        WHEN sqlc.arg('di_enabled')::boolean = false THEN false
        WHEN sqlc.narg('reset_probe')::boolean = true THEN false
        ELSE di_llm_probed
    END,
    discovery_profile = CASE
        WHEN sqlc.arg('di_enabled')::boolean THEN 'deep'
        ELSE 'off'
    END,
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateKnowledgeDIProbed :one
UPDATE gratia.knowledge
SET di_llm_id = COALESCE(sqlc.narg('di_llm_id'), di_llm_id),
    di_llm_probed = sqlc.arg('di_llm_probed'),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpsertKnowledgeDIRejectedKey :exec
INSERT INTO gratia.knowledge_di_rejected_keys (knowledge_id, product_key)
VALUES (sqlc.arg('knowledge_id'), sqlc.arg('product_key'))
ON CONFLICT (knowledge_id, product_key) DO NOTHING;

-- name: ListKnowledgeDIRejectedKeys :many
SELECT product_key FROM gratia.knowledge_di_rejected_keys
WHERE knowledge_id = sqlc.arg('knowledge_id')
ORDER BY product_key ASC;

-- name: IsKnowledgeDIRejectedKey :one
SELECT EXISTS(
    SELECT 1 FROM gratia.knowledge_di_rejected_keys
    WHERE knowledge_id = sqlc.arg('knowledge_id')
      AND product_key = sqlc.arg('product_key')
)::boolean AS rejected;
