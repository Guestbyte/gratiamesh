-- name: CreateKnowledge :one
INSERT INTO gratia.knowledge (name, slug, description, content_type, file_name, file_size, source_type, s3_prefix, s3_bucket)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING *;

-- name: CreateKnowledgeForOwner :one
INSERT INTO gratia.knowledge (
    name, slug, description, content_type, file_name, file_size, source_type,
    s3_prefix, s3_bucket, embedding_llm_id, owner_user_id
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11
)
RETURNING *;

-- name: ListKnowledgeByOwner :many
SELECT * FROM gratia.knowledge
WHERE owner_user_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: GetKnowledgeByOwner :one
SELECT * FROM gratia.knowledge
WHERE id = $1 AND owner_user_id = $2;

-- name: DeleteKnowledgeByOwner :one
DELETE FROM gratia.knowledge
WHERE id = $1 AND owner_user_id = $2
RETURNING storage_key;

-- name: ListKnowledgeOwnerIDs :many
SELECT id FROM gratia.knowledge
WHERE owner_user_id = $1
ORDER BY created_at DESC;

-- name: CreateKnowledgeCollection :one
INSERT INTO gratia.knowledge (
    name, slug, description, source_type, s3_prefix, s3_bucket, embedding_llm_id, status,
    s3_connection_mode, datasource_id, s3_inline_config, sync_schedule, next_sync_at,
    drive_connection_mode, drive_inline_config, drive_folder_id,
    git_connection_mode, git_inline_config, git_path_prefix, git_branch,
    web_inline_config,
    microsoft365_connection_mode, microsoft365_inline_config, microsoft365_folder_path,
    microsoft365_file_pattern, microsoft365_recursive,
    azure_blob_connection_mode, azure_blob_inline_config, azure_blob_prefix, azure_blob_file_pattern,
    azure_search_connection_mode, azure_search_inline_config,
    sftp_inline_config,
    extraction_mode,
    discovery_profile,
    di_enabled, di_auto_create_dp, di_schema_drift_on_sync, di_llm_id,
    s3_inline_secret_enc, drive_inline_secret_enc, git_inline_secret_enc,
    web_inline_secret_enc, microsoft365_inline_secret_enc,
    azure_blob_inline_secret_enc, azure_search_inline_secret_enc,
    sftp_inline_secret_enc
)
VALUES (
    $1, $2, $3, $4, $5, $6, $7, 'pending', $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25,
    $26, $27, $28, $29,
    sqlc.narg('azure_search_connection_mode'), sqlc.narg('azure_search_inline_config'),
    sqlc.narg('sftp_inline_config'),
    COALESCE(NULLIF(sqlc.arg('extraction_mode')::text, ''), 'inherit'),
    COALESCE(NULLIF(sqlc.arg('discovery_profile')::text, ''), 'off'),
    COALESCE(sqlc.narg('di_enabled')::boolean, false),
    COALESCE(sqlc.narg('di_auto_create_dp')::boolean, false),
    COALESCE(sqlc.narg('di_schema_drift_on_sync')::boolean, false),
    sqlc.narg('di_llm_id')::uuid,
    sqlc.narg('s3_inline_secret_enc'),
    sqlc.narg('drive_inline_secret_enc'),
    sqlc.narg('git_inline_secret_enc'),
    sqlc.narg('web_inline_secret_enc'),
    sqlc.narg('microsoft365_inline_secret_enc'),
    sqlc.narg('azure_blob_inline_secret_enc'),
    sqlc.narg('azure_search_inline_secret_enc'),
    sqlc.narg('sftp_inline_secret_enc')
)
RETURNING *;

-- name: GetKnowledgeByID :one
SELECT * FROM gratia.knowledge WHERE id = $1;

-- name: GetKnowledgeBySlug :one
SELECT * FROM gratia.knowledge WHERE slug = $1;

-- name: ListKnowledge :many
SELECT * FROM gratia.knowledge ORDER BY created_at DESC LIMIT $1 OFFSET $2;

-- name: UpdateKnowledge :one
UPDATE gratia.knowledge
SET name = $2, description = $3, status = $4, extracted_text = $5, metadata = $6, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateKnowledgeCollection :one
UPDATE gratia.knowledge
SET name = sqlc.arg('name'),
    slug = COALESCE(NULLIF(sqlc.narg('slug')::text, ''), slug),
    description = sqlc.arg('description'),
    source_type = sqlc.arg('source_type'),
    s3_prefix = sqlc.arg('s3_prefix'),
    s3_bucket = sqlc.arg('s3_bucket'),
    embedding_llm_id = sqlc.arg('embedding_llm_id'),
    s3_inline_config = COALESCE(sqlc.narg('s3_inline_config')::jsonb, s3_inline_config),
    s3_inline_secret_enc = CASE
        WHEN sqlc.narg('s3_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('s3_inline_secret_enc')::bytea
        ELSE s3_inline_secret_enc
    END,
    drive_inline_config = COALESCE(sqlc.narg('drive_inline_config')::jsonb, drive_inline_config),
    drive_inline_secret_enc = CASE
        WHEN sqlc.narg('drive_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('drive_inline_secret_enc')::bytea
        ELSE drive_inline_secret_enc
    END,
    drive_folder_id = sqlc.arg('drive_folder_id'),
    git_inline_config = COALESCE(sqlc.narg('git_inline_config')::jsonb, git_inline_config),
    git_inline_secret_enc = CASE
        WHEN sqlc.narg('git_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('git_inline_secret_enc')::bytea
        ELSE git_inline_secret_enc
    END,
    git_path_prefix = COALESCE(sqlc.narg('git_path_prefix'), git_path_prefix),
    git_branch = COALESCE(sqlc.narg('git_branch'), git_branch),
    web_inline_config = COALESCE(sqlc.narg('web_inline_config')::jsonb, web_inline_config),
    web_inline_secret_enc = CASE
        WHEN sqlc.narg('web_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('web_inline_secret_enc')::bytea
        ELSE web_inline_secret_enc
    END,
    microsoft365_inline_config = COALESCE(sqlc.narg('microsoft365_inline_config')::jsonb, microsoft365_inline_config),
    microsoft365_inline_secret_enc = CASE
        WHEN sqlc.narg('microsoft365_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('microsoft365_inline_secret_enc')::bytea
        ELSE microsoft365_inline_secret_enc
    END,
    microsoft365_folder_path = COALESCE(sqlc.narg('microsoft365_folder_path'), microsoft365_folder_path),
    microsoft365_file_pattern = COALESCE(sqlc.narg('microsoft365_file_pattern'), microsoft365_file_pattern),
    microsoft365_recursive = COALESCE(sqlc.narg('microsoft365_recursive'), microsoft365_recursive),
    azure_blob_inline_config = COALESCE(sqlc.narg('azure_blob_inline_config')::jsonb, azure_blob_inline_config),
    azure_blob_inline_secret_enc = CASE
        WHEN sqlc.narg('azure_blob_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('azure_blob_inline_secret_enc')::bytea
        ELSE azure_blob_inline_secret_enc
    END,
    azure_blob_prefix = COALESCE(sqlc.narg('azure_blob_prefix'), azure_blob_prefix),
    azure_blob_file_pattern = COALESCE(sqlc.narg('azure_blob_file_pattern'), azure_blob_file_pattern),
    azure_search_inline_config = COALESCE(sqlc.narg('azure_search_inline_config')::jsonb, azure_search_inline_config),
    azure_search_inline_secret_enc = CASE
        WHEN sqlc.narg('azure_search_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('azure_search_inline_secret_enc')::bytea
        ELSE azure_search_inline_secret_enc
    END,
    sftp_inline_config = COALESCE(sqlc.narg('sftp_inline_config')::jsonb, sftp_inline_config),
    sftp_inline_secret_enc = CASE
        WHEN sqlc.narg('sftp_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('sftp_inline_secret_enc')::bytea
        ELSE sftp_inline_secret_enc
    END,
    extraction_mode = COALESCE(sqlc.narg('extraction_mode'), extraction_mode),
    extraction_ocr_mode = COALESCE(sqlc.narg('extraction_ocr_mode'), extraction_ocr_mode),
    discovery_profile = COALESCE(sqlc.narg('discovery_profile'), discovery_profile),
    di_enabled = COALESCE(sqlc.narg('di_enabled')::boolean, di_enabled),
    di_auto_create_dp = COALESCE(sqlc.narg('di_auto_create_dp')::boolean, di_auto_create_dp),
    di_schema_drift_on_sync = COALESCE(sqlc.narg('di_schema_drift_on_sync')::boolean, di_schema_drift_on_sync),
    di_llm_id = CASE WHEN sqlc.arg('di_llm_id_set')::boolean THEN sqlc.narg('di_llm_id')::uuid ELSE di_llm_id END,
    di_llm_probed = COALESCE(sqlc.narg('di_llm_probed')::boolean, di_llm_probed),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateKnowledgeStatus :exec
UPDATE gratia.knowledge SET status = $2, updated_at = now() WHERE id = $1;

-- name: UpdateKnowledgeError :exec
UPDATE gratia.knowledge
SET status = 'error', error_count = error_count + 1, last_error = $2, updated_at = now()
WHERE id = $1;

-- name: ClearKnowledgeLastError :exec
UPDATE gratia.knowledge
SET last_error = NULL, updated_at = now()
WHERE id = $1;

-- name: DeleteKnowledge :one
DELETE FROM gratia.knowledge WHERE id = $1 RETURNING storage_key;

-- name: CountKnowledge :one
SELECT COUNT(*) FROM gratia.knowledge;

-- name: CountKnowledgeByStatus :many
SELECT status, COUNT(*) FROM gratia.knowledge GROUP BY status;

-- name: UpdateKnowledgeSyncState :exec
UPDATE gratia.knowledge
SET last_synced_at = $2, next_sync_at = $3, updated_at = now()
WHERE id = $1;

-- name: UpdateKnowledgeSyncSchedule :one
UPDATE gratia.knowledge
SET sync_schedule = $2, next_sync_at = $3, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: TryAcquireKnowledgeIndexLock :one
UPDATE gratia.knowledge
SET index_started_at = now(),
    index_lock_owner = sqlc.arg('owner'),
    updated_at = now()
WHERE id = sqlc.arg('id')
  AND (
    index_started_at IS NULL
    OR index_started_at < now() - make_interval(secs => sqlc.arg('stale_secs')::int)
  )
RETURNING *;

-- name: ReleaseKnowledgeIndexLock :exec
UPDATE gratia.knowledge
SET index_started_at = NULL,
    index_lock_owner = NULL,
    last_index_completed_at = now(),
    last_index_duration_secs = GREATEST(sqlc.arg('duration_secs')::int, last_index_duration_secs),
    updated_at = now()
WHERE id = sqlc.arg('id')
  AND index_lock_owner = sqlc.arg('owner');

-- name: ForceReleaseKnowledgeIndexLock :exec
UPDATE gratia.knowledge
SET index_started_at = NULL,
    index_lock_owner = NULL,
    updated_at = now()
WHERE id = $1
  AND index_started_at IS NOT NULL;

-- name: ListKnowledgeDueForS3Sync :many
SELECT * FROM gratia.knowledge
WHERE source_type = 's3'
  AND sync_schedule IS NOT NULL AND sync_schedule <> ''
  AND (next_sync_at IS NULL OR next_sync_at <= now())
ORDER BY next_sync_at NULLS FIRST
LIMIT $1;

-- name: ListKnowledgeDueForDriveSync :many
SELECT * FROM gratia.knowledge
WHERE source_type = 'drive'
  AND sync_schedule IS NOT NULL AND sync_schedule <> ''
  AND (next_sync_at IS NULL OR next_sync_at <= now())
ORDER BY next_sync_at NULLS FIRST
LIMIT $1;

-- name: ListKnowledgeDueForGitSync :many
SELECT * FROM gratia.knowledge
WHERE source_type = 'git'
  AND sync_schedule IS NOT NULL AND sync_schedule <> ''
  AND (next_sync_at IS NULL OR next_sync_at <= now())
ORDER BY next_sync_at NULLS FIRST
LIMIT $1;

-- name: ListKnowledgeDueForWebSync :many
SELECT * FROM gratia.knowledge
WHERE source_type = 'web'
  AND sync_schedule IS NOT NULL AND sync_schedule <> ''
  AND (next_sync_at IS NULL OR next_sync_at <= now())
ORDER BY next_sync_at NULLS FIRST
LIMIT $1;

-- name: ListKnowledgeDueForMicrosoft365Sync :many
SELECT * FROM gratia.knowledge
WHERE source_type = 'microsoft365'
  AND sync_schedule IS NOT NULL AND sync_schedule <> ''
  AND (next_sync_at IS NULL OR next_sync_at <= now())
ORDER BY next_sync_at NULLS FIRST
LIMIT $1;

-- name: ListKnowledgeDueForRSSSync :many
SELECT * FROM gratia.knowledge
WHERE source_type = 'rss'
  AND sync_schedule IS NOT NULL AND sync_schedule <> ''
  AND (next_sync_at IS NULL OR next_sync_at <= now())
ORDER BY next_sync_at NULLS FIRST
LIMIT $1;

-- name: ListKnowledgeDueForAzureBlobSync :many
SELECT * FROM gratia.knowledge
WHERE source_type = 'azure_blob'
  AND sync_schedule IS NOT NULL AND sync_schedule <> ''
  AND (next_sync_at IS NULL OR next_sync_at <= now())
ORDER BY next_sync_at NULLS FIRST
LIMIT $1;

-- name: ListKnowledgeDueForSFTPSync :many
SELECT * FROM gratia.knowledge
WHERE source_type = 'sftp'
  AND sync_schedule IS NOT NULL AND sync_schedule <> ''
  AND (next_sync_at IS NULL OR next_sync_at <= now())
ORDER BY next_sync_at NULLS FIRST
LIMIT $1;

-- name: UpdateKnowledgeSFTPConfig :one
UPDATE gratia.knowledge
SET sftp_inline_config = COALESCE(sqlc.narg('sftp_inline_config')::jsonb, sftp_inline_config),
    sftp_inline_secret_enc = CASE
        WHEN sqlc.narg('sftp_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('sftp_inline_secret_enc')::bytea
        ELSE sftp_inline_secret_enc
    END,
    sync_schedule = COALESCE(sqlc.narg('sync_schedule'), sync_schedule),
    next_sync_at = COALESCE(sqlc.narg('next_sync_at'), next_sync_at),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateKnowledgeAzureBlobConfig :one
UPDATE gratia.knowledge
SET azure_blob_connection_mode = COALESCE(sqlc.narg('azure_blob_connection_mode'), azure_blob_connection_mode),
    azure_blob_inline_config = COALESCE(sqlc.narg('azure_blob_inline_config')::jsonb, azure_blob_inline_config),
    azure_blob_inline_secret_enc = CASE
        WHEN sqlc.narg('azure_blob_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('azure_blob_inline_secret_enc')::bytea
        ELSE azure_blob_inline_secret_enc
    END,
    azure_blob_prefix = COALESCE(sqlc.narg('azure_blob_prefix'), azure_blob_prefix),
    azure_blob_file_pattern = COALESCE(sqlc.narg('azure_blob_file_pattern'), azure_blob_file_pattern),
    datasource_id = COALESCE(sqlc.narg('datasource_id'), datasource_id),
    sync_schedule = COALESCE(sqlc.narg('sync_schedule'), sync_schedule),
    next_sync_at = COALESCE(sqlc.narg('next_sync_at'), next_sync_at),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateKnowledgeAzureSearchConfig :one
UPDATE gratia.knowledge
SET azure_search_connection_mode = COALESCE(sqlc.narg('azure_search_connection_mode'), azure_search_connection_mode),
    azure_search_inline_config = COALESCE(sqlc.narg('azure_search_inline_config')::jsonb, azure_search_inline_config),
    azure_search_inline_secret_enc = CASE
        WHEN sqlc.narg('azure_search_inline_config')::jsonb IS NOT NULL THEN sqlc.narg('azure_search_inline_secret_enc')::bytea
        ELSE azure_search_inline_secret_enc
    END,
    datasource_id = COALESCE(sqlc.narg('datasource_id'), datasource_id),
    updated_at = now()
WHERE id = sqlc.arg('id')
RETURNING *;

-- name: UpdateKnowledgeMicrosoft365SiteDrive :exec
UPDATE gratia.knowledge
SET microsoft365_site_id = COALESCE(sqlc.narg('site_id'), microsoft365_site_id),
    microsoft365_drive_id = COALESCE(sqlc.narg('drive_id'), microsoft365_drive_id),
    updated_at = now()
WHERE id = sqlc.arg('id');

-- name: UpdateKnowledgeGitLastCommit :exec
UPDATE gratia.knowledge
SET git_last_commit_sha = $2, updated_at = now()
WHERE id = $1;

-- name: UpdateKnowledgeWebCrawlState :exec
UPDATE gratia.knowledge
SET web_last_crawl_at = $2, web_page_count = $3, updated_at = now()
WHERE id = $1;

-- name: UpdateKnowledgeExtractionOCRMode :one
UPDATE gratia.knowledge
SET extraction_ocr_mode = $2, updated_at = now()
WHERE id = $1
RETURNING *;

-- name: UpdateKnowledgeDataPolicy :exec
UPDATE gratia.knowledge
SET data_classification = sqlc.arg('data_classification'),
    contains_pii = sqlc.arg('contains_pii'),
    updated_at = now()
WHERE id = sqlc.arg('id');

