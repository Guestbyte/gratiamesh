-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN (
            'files', 's3', 'drive', 'git', 'web', 'rss', 'graph', 'microsoft365',
            'azure_blob', 'azure_ai_search', 'sftp'
        ));

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS sftp_inline_config JSONB,
    ADD COLUMN IF NOT EXISTS sftp_inline_secret_enc BYTEA;

CREATE INDEX IF NOT EXISTS knowledge_sftp_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 'sftp'
      AND sync_schedule IS NOT NULL
      AND sync_schedule <> '';

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('SyncKnowledgeSFTPJob', 'SFTP sync list/enqueue/tombstone/finalize/archive')
ON CONFLICT (kind) DO NOTHING;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP CONSTRAINT IF EXISTS knowledge_source_type_check;

ALTER TABLE gratia.knowledge
    ADD CONSTRAINT knowledge_source_type_check
        CHECK (source_type IN (
            'files', 's3', 'drive', 'git', 'web', 'rss', 'graph', 'microsoft365',
            'azure_blob', 'azure_ai_search'
        ));

DROP INDEX IF EXISTS knowledge_sftp_sync_schedule_idx;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS sftp_inline_secret_enc,
    DROP COLUMN IF EXISTS sftp_inline_config;

DELETE FROM gratia.background_job_kind_policy WHERE kind = 'SyncKnowledgeSFTPJob';

-- +goose StatementEnd
