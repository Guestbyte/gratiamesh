-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS hnsw_partial_min_chunks INT NOT NULL DEFAULT 5000;

COMMENT ON COLUMN gratia.app_settings.hnsw_partial_min_chunks IS
    'Collections with at least this many embedded chunks get their own partial HNSW index.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS hnsw_partial_min_chunks;
-- +goose StatementEnd
