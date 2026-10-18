-- +goose Up
-- +goose StatementBegin

CREATE TABLE gratia.tool_invocations (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    request_id    TEXT,
    agent_id      UUID REFERENCES gratia.agents(id) ON DELETE SET NULL,
    run_id        UUID,
    session_id    UUID,
    tool_id       UUID REFERENCES gratia.tools(id) ON DELETE SET NULL,
    tool_name     TEXT NOT NULL,
    tool_type     TEXT NOT NULL DEFAULT 'mcp',
    mcp_server    TEXT,
    mcp_tool      TEXT,
    args_hash     TEXT,
    latency_ms    INT NOT NULL DEFAULT 0,
    ok            BOOLEAN NOT NULL DEFAULT false,
    error_code    TEXT,
    error_message TEXT,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.tool_invocations (agent_id, created_at DESC);
CREATE INDEX ON gratia.tool_invocations (tool_id, created_at DESC);
CREATE INDEX ON gratia.tool_invocations (created_at DESC);

COMMENT ON TABLE gratia.tool_invocations IS
  'Audit log for synchronous tool executions (MCP Phase 1). Args stored as SHA-256 hash only.';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.tool_invocations;
-- +goose StatementEnd
