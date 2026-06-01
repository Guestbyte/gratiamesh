-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS index_started_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS index_lock_owner TEXT,
    ADD COLUMN IF NOT EXISTS last_index_completed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS last_index_duration_secs INT NOT NULL DEFAULT 0;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS last_index_duration_secs,
    DROP COLUMN IF EXISTS last_index_completed_at,
    DROP COLUMN IF EXISTS index_lock_owner,
    DROP COLUMN IF EXISTS index_started_at;

-- +goose StatementEnd
