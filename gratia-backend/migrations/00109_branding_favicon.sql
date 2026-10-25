-- +goose Up
-- +goose StatementBegin
-- End-user chat P2: favicon upload (mirrors branding avatar storage).
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS branding_favicon_mime TEXT,
    ADD COLUMN IF NOT EXISTS branding_favicon_data BYTEA,
    ADD COLUMN IF NOT EXISTS branding_favicon_storage_key TEXT;

COMMENT ON COLUMN gratia.app_settings.branding_favicon_mime IS
    'MIME type for end-user favicon (PNG/JPEG/GIF/WebP).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS branding_favicon_storage_key,
    DROP COLUMN IF EXISTS branding_favicon_data,
    DROP COLUMN IF EXISTS branding_favicon_mime;
-- +goose StatementEnd
