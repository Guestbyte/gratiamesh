-- +goose Up
-- +goose StatementBegin
-- Caps Graph/Drive (and similar) remote downloads into the worker before Put+extract.
-- Default 50 MiB matches extraction_max_bytes so a file that downloads can still be parsed.
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS knowledge_download_max_bytes BIGINT NOT NULL DEFAULT 52428800
        CHECK (knowledge_download_max_bytes >= 1048576 AND knowledge_download_max_bytes <= 524288000);

COMMENT ON COLUMN gratia.app_settings.knowledge_download_max_bytes IS
    'Max bytes per remote knowledge file download (Microsoft 365, Drive, …). Default 50 MiB.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS knowledge_download_max_bytes;
-- +goose StatementEnd
