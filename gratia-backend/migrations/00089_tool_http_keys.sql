-- +goose Up
-- +goose StatementBegin
-- Per-endpoint Function URL keys (tk_*). PLAN_TOOL_EXTERNAL_ACCESS §4.1 / fase 1b.

CREATE TABLE IF NOT EXISTS gratia.tool_http_keys (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    endpoint_id   UUID NOT NULL REFERENCES gratia.tool_http_endpoints(id) ON DELETE CASCADE,
    name          TEXT NOT NULL,
    key_prefix    TEXT NOT NULL,
    key_hash      TEXT NOT NULL UNIQUE,
    expires_at    TIMESTAMPTZ,
    last_used_at  TIMESTAMPTZ,
    revoked_at    TIMESTAMPTZ,
    created_by    UUID REFERENCES gratia.users(id),
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT tool_http_keys_name_len CHECK (char_length(name) BETWEEN 1 AND 128),
    CONSTRAINT tool_http_keys_prefix_len CHECK (char_length(key_prefix) BETWEEN 4 AND 16)
);

CREATE INDEX IF NOT EXISTS tool_http_keys_endpoint_idx
    ON gratia.tool_http_keys (endpoint_id)
    WHERE revoked_at IS NULL;

COMMENT ON TABLE gratia.tool_http_keys IS
  'Scoped API keys (tk_*) for POST /api/v1/t/{endpoint_id}; least privilege vs user sl_*.';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.tool_http_keys_endpoint_idx;
DROP TABLE IF EXISTS gratia.tool_http_keys;
-- +goose StatementEnd
