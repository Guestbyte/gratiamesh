-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS memory_config JSONB NOT NULL DEFAULT '{"enabled":false,"backend_url":"","has_root_token":false}'::jsonb;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS memory_config;
-- +goose StatementEnd
