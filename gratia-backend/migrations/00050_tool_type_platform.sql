-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.tools DROP CONSTRAINT IF EXISTS tools_tool_type_check;
ALTER TABLE gratia.tools
    ADD CONSTRAINT tools_tool_type_check
    CHECK (tool_type IN ('api', 'sql', 'rag', 'mcp', 'platform'));

COMMENT ON CONSTRAINT tools_tool_type_check ON gratia.tools IS
    'api/sql/rag reserved; mcp = sandbox/external; platform = in-process GratiaMesh ops tools';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.tools DROP CONSTRAINT IF EXISTS tools_tool_type_check;
ALTER TABLE gratia.tools
    ADD CONSTRAINT tools_tool_type_check
    CHECK (tool_type IN ('api', 'sql', 'rag', 'mcp'));
-- +goose StatementEnd
