-- +goose Up
-- +goose StatementBegin
-- Opt-in HTTP Function URL for MCP tools. See docs/PLAN_TOOL_EXTERNAL_ACCESS.md.

CREATE TABLE IF NOT EXISTS gratia.tool_http_endpoints (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tool_id                 UUID NOT NULL UNIQUE REFERENCES gratia.tools(id) ON DELETE CASCADE,
    enabled                 BOOLEAN NOT NULL DEFAULT false,
    rate_limit_per_minute   INT NOT NULL DEFAULT 60,
    max_body_bytes          INT NOT NULL DEFAULT 65536,
    timeout_ms              INT NOT NULL DEFAULT 30000
                            CHECK (timeout_ms >= 1000 AND timeout_ms <= 60000),
    ip_allowlist            INET[] NULL,
    created_by              UUID REFERENCES gratia.users(id),
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS tool_http_endpoints_enabled_idx
    ON gratia.tool_http_endpoints (enabled)
    WHERE enabled = true;

COMMENT ON TABLE gratia.tool_http_endpoints IS
  'Opt-in sync HTTP invoke for MCP tools (POST /api/v1/t/{id}); auth is user sl_* (V1).';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.tool_http_endpoints_enabled_idx;
DROP TABLE IF EXISTS gratia.tool_http_endpoints;
-- +goose StatementEnd
