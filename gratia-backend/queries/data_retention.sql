-- name: GetDataRetention :one
SELECT id, chat_days, usage_days, audit_days, export_days, updated_at
FROM gratia.data_retention
WHERE id = true;

-- name: UpdateDataRetention :one
UPDATE gratia.data_retention
SET chat_days = $1, usage_days = $2, audit_days = $3, export_days = $4, updated_at = now()
WHERE id = true
RETURNING id, chat_days, usage_days, audit_days, export_days, updated_at;

-- name: ListExpiredChatAttachmentKeys :many
SELECT ca.storage_key
FROM gratia.chat_attachments ca
JOIN gratia.chat_sessions s ON s.id = ca.session_id
WHERE s.last_active_at < $1 AND ca.storage_key <> '';

-- name: PurgeChatSessionsOlderThan :execrows
DELETE FROM gratia.chat_sessions
WHERE last_active_at < $1;

-- name: PurgeUsageLogOlderThan :execrows
DELETE FROM gratia.usage_log
WHERE created_at < $1;

-- name: PurgeAuditEventsOlderThan :execrows
DELETE FROM gratia.audit_events
WHERE created_at < $1;

-- name: ListExpiredConfigExports :many
SELECT id, s3_key
FROM gratia.config_exports
WHERE created_at < $1;

-- name: DeleteConfigExport :exec
DELETE FROM gratia.config_exports WHERE id = $1;

-- name: ListUserStorageKeys :many
SELECT storage_key FROM gratia.chat_attachments
WHERE user_id = $1 AND storage_key <> ''
UNION
SELECT storage_key FROM gratia.knowledge
WHERE owner_user_id = $1 AND storage_key IS NOT NULL AND storage_key <> ''
UNION
SELECT d.storage_key FROM gratia.knowledge_documents d
JOIN gratia.knowledge k ON k.id = d.knowledge_id
WHERE k.owner_user_id = $1 AND d.storage_key IS NOT NULL AND d.storage_key <> ''
UNION
SELECT storage_key FROM gratia.agent_sandbox_snapshots
WHERE user_id = $1 AND storage_key <> '';

-- name: ListReferencedStorageKeys :many
SELECT storage_key AS object_key FROM gratia.knowledge
WHERE storage_key IS NOT NULL AND storage_key <> ''
UNION
SELECT storage_key FROM gratia.knowledge_documents
WHERE storage_key IS NOT NULL AND storage_key <> ''
UNION
SELECT storage_key FROM gratia.chat_attachments
WHERE storage_key <> ''
UNION
SELECT avatar_storage_key FROM gratia.agents
WHERE avatar_storage_key IS NOT NULL AND avatar_storage_key <> ''
UNION
SELECT avatar_storage_key FROM gratia.llms
WHERE avatar_storage_key IS NOT NULL AND avatar_storage_key <> ''
UNION
SELECT branding_avatar_storage_key FROM gratia.app_settings
WHERE branding_avatar_storage_key IS NOT NULL AND branding_avatar_storage_key <> ''
UNION
SELECT s3_key FROM gratia.config_exports
WHERE s3_key IS NOT NULL AND s3_key <> ''
UNION
SELECT storage_key FROM gratia.agent_sandbox_artifacts
WHERE storage_key <> ''
UNION
SELECT storage_key FROM gratia.agent_sandbox_snapshots
WHERE storage_key <> '';

-- name: ListKnowledgePlainInline :many
SELECT id,
       s3_inline_config, s3_inline_secret_enc,
       drive_inline_config, drive_inline_secret_enc,
       git_inline_config, git_inline_secret_enc,
       web_inline_config, web_inline_secret_enc,
       microsoft365_inline_config, microsoft365_inline_secret_enc
FROM gratia.knowledge
WHERE (
    s3_inline_secret_enc IS NULL
    OR drive_inline_secret_enc IS NULL
    OR git_inline_secret_enc IS NULL
    OR web_inline_secret_enc IS NULL
    OR microsoft365_inline_secret_enc IS NULL
)
ORDER BY updated_at DESC
LIMIT $1;

-- name: SealKnowledgeInline :exec
UPDATE gratia.knowledge
SET s3_inline_config = $2,
    s3_inline_secret_enc = $3,
    drive_inline_config = $4,
    drive_inline_secret_enc = $5,
    git_inline_config = $6,
    git_inline_secret_enc = $7,
    web_inline_config = $8,
    web_inline_secret_enc = $9,
    microsoft365_inline_config = $10,
    microsoft365_inline_secret_enc = $11,
    updated_at = now()
WHERE id = $1;
