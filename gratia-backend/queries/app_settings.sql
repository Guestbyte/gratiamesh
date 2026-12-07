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
    dashboard_stats_hours = $15,
    knowledge_s3_max_objects = $16,
    knowledge_s3_max_enqueue = $17,
    knowledge_s3_enqueue_batch = $18,
    knowledge_ingest_max_pending = $19,
    default_user_token_quota = $20,
    default_agent_token_quota = $21,
    default_llm_token_quota = $22,
    token_quota_timezone = $23,
    extraction_mode = $24,
    extraction_ocr_enabled = $25,
    extraction_ocr_llm_id = $26,
    extraction_ocr_config = $27,
    extraction_max_bytes = $28,
    max_concurrent_jobs = $29,
    job_retention_days = $30,
    autoscaling_config = $31,
    brand_theme = $32,
    show_powered_by = $33,
    entity_extraction_llm_id = $34,
    default_eval_judge_llm_id = $35,
    eval_hard_gate_enabled = $36,
    smtp_host = $37,
    smtp_port = $38,
    smtp_tls = $39,
    smtp_from = $40,
    smtp_username = $41,
    smtp_password_enc = COALESCE(sqlc.narg('smtp_password_enc')::bytea, smtp_password_enc),
    token_quota_warn_percent = $42,
    alert_default_recipients = COALESCE(sqlc.narg('alert_default_recipients')::jsonb, alert_default_recipients),
    alert_rules = COALESCE(sqlc.narg('alert_rules')::jsonb, alert_rules),
    hnsw_partial_min_chunks = $43,
    knowledge_download_max_bytes = $44,
    data_product_bind_requires_passed = $45,
    updated_at = now()
RETURNING *;

-- name: SetBrandingAvatar :one
UPDATE gratia.app_settings
SET branding_avatar_mime = $1,
    branding_avatar_data = $2,
    branding_logo_url = '/api/v1/branding/avatar',
    updated_at = now()
RETURNING *;

-- name: ClearBrandingAvatar :one
UPDATE gratia.app_settings
SET branding_avatar_mime = NULL,
    branding_avatar_data = NULL,
    branding_logo_url = NULL,
    updated_at = now()
RETURNING *;
