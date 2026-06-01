-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS storage_key TEXT;

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS branding_avatar_storage_key TEXT;

ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS avatar_storage_key TEXT;

CREATE TABLE IF NOT EXISTS gratia.chat_attachments (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id   UUID NOT NULL REFERENCES gratia.chat_sessions(id) ON DELETE CASCADE,
    message_id   UUID REFERENCES gratia.chat_messages(id) ON DELETE SET NULL,
    user_id      UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    file_name    TEXT NOT NULL,
    content_type TEXT NOT NULL,
    file_size    BIGINT NOT NULL,
    storage_key  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS chat_attachments_session_idx ON gratia.chat_attachments (session_id, created_at DESC);
CREATE INDEX IF NOT EXISTS chat_attachments_message_idx ON gratia.chat_attachments (message_id) WHERE message_id IS NOT NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS gratia.chat_attachments;

ALTER TABLE gratia.agents DROP COLUMN IF EXISTS avatar_storage_key;
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS branding_avatar_storage_key;
ALTER TABLE gratia.knowledge DROP COLUMN IF EXISTS storage_key;

-- +goose StatementEnd
