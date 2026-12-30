-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.llm_providers
    ADD COLUMN IF NOT EXISTS region TEXT,
    ADD COLUMN IF NOT EXISTS zdr BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS no_training BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS mask_pii BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS allowed_llm_regions TEXT[] NOT NULL DEFAULT '{}';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS allowed_llm_regions;

ALTER TABLE gratia.llm_providers
    DROP COLUMN IF EXISTS mask_pii,
    DROP COLUMN IF EXISTS no_training,
    DROP COLUMN IF EXISTS zdr,
    DROP COLUMN IF EXISTS region;
-- +goose StatementEnd
