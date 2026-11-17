-- +goose Up
-- Allow/deny tool names per agent (runtime filter after catalog bind).
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS tool_policy JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN gratia.agents.tool_policy IS
    'Optional {"allow":["tool_a"],"deny":["tool_b"]}. Empty allow = no allowlist. Deny always wins.';

-- +goose Down
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS tool_policy;
