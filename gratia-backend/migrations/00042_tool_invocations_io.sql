-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.tool_invocations
    ADD COLUMN IF NOT EXISTS args_json JSONB,
    ADD COLUMN IF NOT EXISTS result_text TEXT;

COMMENT ON COLUMN gratia.tool_invocations.args_json IS
  'Tool call arguments (truncated). args_hash retained for dedup/audit.';
COMMENT ON COLUMN gratia.tool_invocations.result_text IS
  'Tool result text preview (truncated). Errors also in error_message.';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.tool_invocations
    DROP COLUMN IF EXISTS result_text,
    DROP COLUMN IF EXISTS args_json;

-- +goose StatementEnd
