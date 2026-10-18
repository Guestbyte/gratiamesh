-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS s3_connection_mode TEXT
        CHECK (s3_connection_mode IS NULL OR s3_connection_mode IN (
            'platform', 'external_datasource', 'external_inline'
        )),
    ADD COLUMN IF NOT EXISTS datasource_id UUID
        REFERENCES gratia.datasources(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS s3_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS sync_schedule TEXT,
    ADD COLUMN IF NOT EXISTS last_synced_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS next_sync_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS knowledge_s3_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 's3' AND sync_schedule IS NOT NULL AND sync_schedule <> '';

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN ('postgres', 'mysql', 'sqlserver', 'oracle', 's3', 'minio'));

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS knowledge_s3_max_objects INT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS knowledge_s3_max_enqueue INT NOT NULL DEFAULT 5000,
    ADD COLUMN IF NOT EXISTS knowledge_s3_enqueue_batch INT NOT NULL DEFAULT 100,
    ADD COLUMN IF NOT EXISTS knowledge_ingest_max_pending INT NOT NULL DEFAULT 500;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS knowledge_ingest_max_pending,
    DROP COLUMN IF EXISTS knowledge_s3_enqueue_batch,
    DROP COLUMN IF EXISTS knowledge_s3_max_enqueue,
    DROP COLUMN IF EXISTS knowledge_s3_max_objects;

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN ('postgres', 'mysql', 'sqlserver', 'oracle'));

DROP INDEX IF EXISTS gratia.knowledge_s3_sync_schedule_idx;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS next_sync_at,
    DROP COLUMN IF EXISTS last_synced_at,
    DROP COLUMN IF EXISTS sync_schedule,
    DROP COLUMN IF EXISTS s3_inline_config,
    DROP COLUMN IF EXISTS datasource_id,
    DROP COLUMN IF EXISTS s3_connection_mode;

-- +goose StatementEnd
