-- +goose Up
-- +goose StatementBegin
-- Phase 2 sandbox autoscaling: index for tool_invocations agg by mcp_server.
CREATE INDEX IF NOT EXISTS idx_tool_invocations_mcp_server_created
    ON gratia.tool_invocations (mcp_server, created_at DESC)
    WHERE mcp_server IS NOT NULL AND mcp_server <> '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.idx_tool_invocations_mcp_server_created;
-- +goose StatementEnd
