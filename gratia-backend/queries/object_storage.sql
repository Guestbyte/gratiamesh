-- name: UpdateKnowledgeStorageKey :exec
UPDATE gratia.knowledge SET storage_key = $2, updated_at = now() WHERE id = $1;

-- name: GetKnowledgeStorageKey :one
SELECT storage_key FROM gratia.knowledge WHERE id = $1;

-- name: SetBrandingAvatarObject :one
UPDATE gratia.app_settings
SET branding_avatar_mime = $1,
    branding_avatar_data = NULL,
    branding_avatar_storage_key = $2,
    branding_logo_url = '/api/v1/branding/avatar',
    updated_at = now()
RETURNING *;

-- name: ClearBrandingAvatarObject :one
UPDATE gratia.app_settings
SET branding_avatar_mime = NULL,
    branding_avatar_data = NULL,
    branding_avatar_storage_key = NULL,
    branding_logo_url = NULL,
    updated_at = now()
RETURNING *;

-- name: SetBrandingFaviconObject :one
UPDATE gratia.app_settings
SET branding_favicon_mime = $1,
    branding_favicon_data = NULL,
    branding_favicon_storage_key = $2,
    updated_at = now()
RETURNING *;

-- name: SetBrandingFavicon :one
UPDATE gratia.app_settings
SET branding_favicon_mime = $1,
    branding_favicon_data = $2,
    branding_favicon_storage_key = NULL,
    updated_at = now()
RETURNING *;

-- name: ClearBrandingFaviconObject :one
UPDATE gratia.app_settings
SET branding_favicon_mime = NULL,
    branding_favicon_data = NULL,
    branding_favicon_storage_key = NULL,
    updated_at = now()
RETURNING *;

-- name: SetAgentAvatarStorageKey :one
UPDATE gratia.agents
SET avatar_storage_key = $2,
    avatar_url = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ClearAgentAvatarStorageKey :one
UPDATE gratia.agents
SET avatar_storage_key = NULL,
    avatar_url = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: SetLLMAvatarStorageKey :one
UPDATE gratia.llms
SET avatar_storage_key = $2,
    avatar_url = $3,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: ClearLLMAvatarStorageKey :one
UPDATE gratia.llms
SET avatar_storage_key = NULL,
    avatar_url = NULL,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: CreateChatAttachment :one
INSERT INTO gratia.chat_attachments (id, session_id, user_id, file_name, content_type, file_size, storage_key)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: GetChatAttachmentByID :one
SELECT * FROM gratia.chat_attachments WHERE id = $1;

-- name: ListChatAttachmentsBySession :many
SELECT * FROM gratia.chat_attachments WHERE session_id = $1 ORDER BY created_at ASC;

-- name: LinkChatAttachmentToMessage :exec
UPDATE gratia.chat_attachments SET message_id = $2 WHERE id = $1 AND message_id IS NULL;

-- name: GetChatAttachmentForSession :one
SELECT * FROM gratia.chat_attachments WHERE id = $1 AND session_id = $2;

-- name: ListChatAttachmentsByMessage :many
SELECT * FROM gratia.chat_attachments WHERE message_id = $1 ORDER BY created_at ASC;
