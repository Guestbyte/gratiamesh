-- +goose Up
-- +goose StatementBegin

CREATE TABLE gratia.sandboxes (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                TEXT NOT NULL UNIQUE,
    runtime_language    TEXT NOT NULL DEFAULT 'python',
    status              TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'deploying', 'running', 'stopped', 'failed')),
    mcp_server_id       UUID REFERENCES gratia.mcp_servers(id) ON DELETE SET NULL,
    internal_base_url   TEXT,
    config              JSONB NOT NULL DEFAULT '{}',
    published_snapshot  JSONB,
    published_at        TIMESTAMPTZ,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.sandbox_commands (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sandbox_id       UUID NOT NULL REFERENCES gratia.sandboxes(id) ON DELETE CASCADE,
    name             TEXT NOT NULL,
    description      TEXT,
    input_schema     JSONB NOT NULL DEFAULT '{"type":"object"}',
    output_schema    JSONB,
    source_code      TEXT NOT NULL DEFAULT '',
    source_language  TEXT NOT NULL DEFAULT 'python',
    version          INT NOT NULL DEFAULT 1,
    enabled          BOOLEAN NOT NULL DEFAULT true,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (sandbox_id, name)
);

CREATE INDEX ON gratia.sandbox_commands (sandbox_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.sandbox_commands;
DROP TABLE IF EXISTS gratia.sandboxes;
-- +goose StatementEnd
