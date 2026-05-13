-- name: GetAppSettings :one
SELECT * FROM gratia.app_settings LIMIT 1;

-- name: UpdateAppSettings :one
UPDATE gratia.app_settings
SET current_embedding_model = $1,
    pending_embedding_model = $2,
    log_level = $3,
    max_concurrent_upstream = $4,
    default_chunk_size = $5,
    default_chunk_overlap = $6,
    hnsw_m = $7,
    hnsw_ef_construction = $8,
    hnsw_ef_search = $9,
    rate_limit_enabled = $10,
    rate_limit_per_minute = $11,
    branding_name = $12,
    branding_logo_url = $13,
    llm_provider_defaults = $14,
    updated_at = now()
RETURNING *;
