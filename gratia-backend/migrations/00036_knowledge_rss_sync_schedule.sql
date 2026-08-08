-- +goose Up
-- +goose StatementBegin
CREATE INDEX IF NOT EXISTS knowledge_rss_sync_schedule_idx
    ON gratia.knowledge (next_sync_at)
    WHERE source_type = 'rss'
      AND sync_schedule IS NOT NULL
      AND sync_schedule <> '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.knowledge_rss_sync_schedule_idx;
-- +goose StatementEnd
