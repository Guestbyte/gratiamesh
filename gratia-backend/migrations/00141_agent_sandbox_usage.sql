-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.agent_sandbox_sessions
    ADD COLUMN IF NOT EXISTS active_seconds BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS cpu_seconds DOUBLE PRECISION NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS peak_memory_bytes BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS artifact_bytes BIGINT NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS snapshot_bytes BIGINT NOT NULL DEFAULT 0;

CREATE INDEX IF NOT EXISTS agent_sandbox_sessions_created_idx
    ON gratia.agent_sandbox_sessions(created_at DESC);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.agent_sandbox_sessions_created_idx;
ALTER TABLE gratia.agent_sandbox_sessions
    DROP COLUMN IF EXISTS snapshot_bytes,
    DROP COLUMN IF EXISTS artifact_bytes,
    DROP COLUMN IF EXISTS peak_memory_bytes,
    DROP COLUMN IF EXISTS cpu_seconds,
    DROP COLUMN IF EXISTS active_seconds;
-- +goose StatementEnd
