-- +goose Up
-- +goose StatementBegin
-- Optional Idempotency-Key cache for POST /api/v1/t/{id} (PLAN_TOOL_EXTERNAL_ACCESS D17 reopen).
-- Same key + same body → replay cached response without re-invoking MCP.
-- Same key + different body → 409 Conflict.

CREATE TABLE IF NOT EXISTS gratia.tool_http_idempotency (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    endpoint_id      UUID NOT NULL REFERENCES gratia.tool_http_endpoints(id) ON DELETE CASCADE,
    idempotency_key  TEXT NOT NULL,
    request_hash     TEXT NOT NULL,
    status_code      INT NOT NULL,
    response_body    JSONB NOT NULL,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at       TIMESTAMPTZ NOT NULL,
    CONSTRAINT tool_http_idempotency_endpoint_key UNIQUE (endpoint_id, idempotency_key),
    CONSTRAINT tool_http_idempotency_key_len CHECK (char_length(idempotency_key) BETWEEN 1 AND 256)
);

CREATE INDEX IF NOT EXISTS tool_http_idempotency_expires_idx
    ON gratia.tool_http_idempotency (expires_at);

COMMENT ON TABLE gratia.tool_http_idempotency IS
  'Cached HTTP responses for Function URL retries; keyed by (endpoint_id, Idempotency-Key).';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.tool_http_idempotency_expires_idx;
DROP TABLE IF EXISTS gratia.tool_http_idempotency;
-- +goose StatementEnd
