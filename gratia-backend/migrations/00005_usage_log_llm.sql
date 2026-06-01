-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.usage_log
    ADD COLUMN IF NOT EXISTS llm_id UUID REFERENCES gratia.llms(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS status_code INT,
    ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'raw';

ALTER TABLE gratia.usage_log DROP CONSTRAINT IF EXISTS usage_log_source_check;
ALTER TABLE gratia.usage_log ADD CONSTRAINT usage_log_source_check
    CHECK (source IN ('raw', 'session'));

CREATE INDEX IF NOT EXISTS usage_log_llm_id_created_at_idx ON gratia.usage_log (llm_id, created_at DESC);
CREATE INDEX IF NOT EXISTS usage_log_created_at_idx ON gratia.usage_log (created_at DESC);
CREATE INDEX IF NOT EXISTS usage_log_operation_created_at_idx ON gratia.usage_log (operation, created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.usage_log_operation_created_at_idx;
DROP INDEX IF EXISTS gratia.usage_log_created_at_idx;
DROP INDEX IF EXISTS gratia.usage_log_llm_id_created_at_idx;
ALTER TABLE gratia.usage_log DROP CONSTRAINT IF EXISTS usage_log_source_check;
ALTER TABLE gratia.usage_log
    DROP COLUMN IF EXISTS source,
    DROP COLUMN IF EXISTS status_code,
    DROP COLUMN IF EXISTS llm_id;
-- +goose StatementEnd
