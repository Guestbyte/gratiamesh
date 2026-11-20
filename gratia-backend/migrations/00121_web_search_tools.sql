-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.tools DROP CONSTRAINT IF EXISTS tools_tool_type_check;
ALTER TABLE gratia.tools
    ADD CONSTRAINT tools_tool_type_check
    CHECK (tool_type IN ('api', 'sql', 'rag', 'mcp', 'platform', 'web_search'));

COMMENT ON CONSTRAINT tools_tool_type_check ON gratia.tools IS
  'Catalog tool kinds; web_search = governed internet search (Tavily/Brave/Serper).';

CREATE TABLE IF NOT EXISTS gratia.tool_quota_daily (
    tool_id UUID NOT NULL REFERENCES gratia.tools(id) ON DELETE CASCADE,
    day     DATE NOT NULL,
    count   INT  NOT NULL DEFAULT 0,
    PRIMARY KEY (tool_id, day)
);

COMMENT ON TABLE gratia.tool_quota_daily IS
  'Per-tool daily call counters (UTC day) for web_search caps.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.tool_quota_daily;

ALTER TABLE gratia.tools DROP CONSTRAINT IF EXISTS tools_tool_type_check;
ALTER TABLE gratia.tools
    ADD CONSTRAINT tools_tool_type_check
    CHECK (tool_type IN ('api', 'sql', 'rag', 'mcp', 'platform'));
-- +goose StatementEnd
