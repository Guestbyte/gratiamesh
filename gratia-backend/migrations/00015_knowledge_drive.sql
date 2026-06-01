-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN ('files', 's3', 'drive'));

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS drive_connection_mode TEXT
        CHECK (drive_connection_mode IS NULL OR drive_connection_mode IN (
            'external_datasource', 'external_inline'
        )),
    ADD COLUMN IF NOT EXISTS drive_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS drive_folder_id TEXT;

CREATE INDEX IF NOT EXISTS knowledge_drive_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 'drive'
      AND sync_schedule IS NOT NULL
      AND sync_schedule <> '';

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN ('postgres', 'mysql', 'sqlserver', 'oracle', 's3', 'minio', 'drive'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP INDEX IF EXISTS gratia.knowledge_drive_sync_schedule_idx;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS drive_folder_id,
    DROP COLUMN IF EXISTS drive_inline_config,
    DROP COLUMN IF EXISTS drive_connection_mode;

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN ('files', 's3'));

ALTER TABLE gratia.datasources
    DROP CONSTRAINT IF EXISTS datasources_kind_check;

ALTER TABLE gratia.datasources
    ADD CONSTRAINT datasources_kind_check
        CHECK (kind IN ('postgres', 'mysql', 'sqlserver', 'oracle', 's3', 'minio'));

-- +goose StatementEnd
