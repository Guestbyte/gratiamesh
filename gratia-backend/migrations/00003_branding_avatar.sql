-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS branding_avatar_mime TEXT,
    ADD COLUMN IF NOT EXISTS branding_avatar_data BYTEA;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS branding_avatar_mime,
    DROP COLUMN IF EXISTS branding_avatar_data;
-- +goose StatementEnd
