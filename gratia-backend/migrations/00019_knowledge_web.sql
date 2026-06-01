-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN ('files', 's3', 'drive', 'git', 'web'));

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS web_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS web_last_crawl_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS web_page_count INT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS knowledge_web_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 'web'
      AND sync_schedule IS NOT NULL
      AND sync_schedule <> '';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS gratia.knowledge_web_sync_schedule_idx;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS web_page_count,
    DROP COLUMN IF EXISTS web_last_crawl_at,
    DROP COLUMN IF EXISTS web_inline_config;

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN ('files', 's3', 'drive', 'git'));

-- +goose StatementEnd
