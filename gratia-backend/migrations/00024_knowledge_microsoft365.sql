-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN (
            'files', 's3', 'drive', 'git', 'web', 'rss', 'graph', 'microsoft365'
        ));

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS microsoft365_connection_mode TEXT
        CHECK (microsoft365_connection_mode IS NULL OR microsoft365_connection_mode IN (
            'external_datasource', 'external_inline'
        )),
    ADD COLUMN IF NOT EXISTS microsoft365_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS microsoft365_folder_path TEXT,
    ADD COLUMN IF NOT EXISTS microsoft365_file_pattern TEXT NOT NULL DEFAULT '*',
    ADD COLUMN IF NOT EXISTS microsoft365_recursive BOOL NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS microsoft365_last_delta_token TEXT,
    ADD COLUMN IF NOT EXISTS microsoft365_site_id TEXT,
    ADD COLUMN IF NOT EXISTS microsoft365_drive_id TEXT;

CREATE INDEX IF NOT EXISTS knowledge_microsoft365_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 'microsoft365'
      AND sync_schedule IS NOT NULL
      AND sync_schedule <> '';

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('SyncKnowledgeMicrosoft365Job', 'Microsoft 365 SharePoint sync list/enqueue/tombstone/finalize')
ON CONFLICT (kind) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DELETE FROM gratia.background_job_kind_policy WHERE kind = 'SyncKnowledgeMicrosoft365Job';

DROP INDEX IF EXISTS gratia.knowledge_microsoft365_sync_schedule_idx;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS microsoft365_drive_id,
    DROP COLUMN IF EXISTS microsoft365_site_id,
    DROP COLUMN IF EXISTS microsoft365_last_delta_token,
    DROP COLUMN IF EXISTS microsoft365_recursive,
    DROP COLUMN IF EXISTS microsoft365_file_pattern,
    DROP COLUMN IF EXISTS microsoft365_folder_path,
    DROP COLUMN IF EXISTS microsoft365_inline_config,
    DROP COLUMN IF EXISTS microsoft365_connection_mode;

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN ('files', 's3', 'drive', 'git', 'web', 'rss', 'graph'));

-- +goose StatementEnd
