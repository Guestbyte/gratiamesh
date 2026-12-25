-- +goose Up
-- Custom schema-first & multi-KB data products (docs/PLAN_CUSTOM_MULTIKB_DP.md):
-- per-link extract_config JSONB on gratia.knowledge_data_products.

-- +goose StatementBegin
ALTER TABLE gratia.knowledge_data_products
    ADD COLUMN IF NOT EXISTS extract_config JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN gratia.knowledge_data_products.extract_config IS
    'Per-link extraction contract: {target_fields, file_globs, filename_regex, extract_mode, match_hint, mode, key_normalize}.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.knowledge_data_products
    DROP COLUMN IF EXISTS extract_config;
-- +goose StatementEnd
