-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.sandbox_commands
    ADD COLUMN IF NOT EXISTS execution_timeout_sec INT NOT NULL DEFAULT 60
        CHECK (execution_timeout_sec > 0 AND execution_timeout_sec <= 3600);

COMMENT ON COLUMN gratia.sandbox_commands.execution_timeout_sec IS
  'Hard limit enforced in MCP runner (subprocess kill). Default 60s.';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.sandbox_commands
    DROP COLUMN IF EXISTS execution_timeout_sec;

-- +goose StatementEnd
