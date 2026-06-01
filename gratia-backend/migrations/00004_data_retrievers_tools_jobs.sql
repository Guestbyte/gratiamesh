-- +goose Up
-- +goose StatementBegin

CREATE TABLE gratia.data_retrievers (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                    TEXT NOT NULL,
    type                    TEXT NOT NULL CHECK (type IN ('sql', 'file')),
    datasource_id           UUID NOT NULL REFERENCES gratia.datasources(id) ON DELETE CASCADE,
    knowledge_id            UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    content_columns         JSONB,
    incremental             BOOLEAN NOT NULL DEFAULT false,
    enabled                 BOOLEAN NOT NULL DEFAULT true,
    sql_query               TEXT,
    incremental_sql_query   TEXT,
    folder_path             TEXT,
    file_pattern            TEXT,
    recursive               BOOLEAN NOT NULL DEFAULT false,
    cron_expression         TEXT,
    last_execution          TIMESTAMPTZ,
    last_sync_status        TEXT,
    last_error_message      TEXT,
    error_count             INT NOT NULL DEFAULT 0,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.data_retrievers (knowledge_id);
CREATE INDEX ON gratia.data_retrievers (datasource_id);

CREATE TABLE gratia.tools (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    tool_type   TEXT NOT NULL CHECK (tool_type IN ('api', 'sql', 'rag', 'mcp')),
    description TEXT,
    config      JSONB NOT NULL DEFAULT '{}',
    enabled     BOOLEAN NOT NULL DEFAULT true,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.agent_tools (
    agent_id UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    tool_id  UUID NOT NULL REFERENCES gratia.tools(id) ON DELETE CASCADE,
    PRIMARY KEY (agent_id, tool_id)
);

CREATE TABLE gratia.mcp_servers (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL UNIQUE,
    url         TEXT NOT NULL,
    enabled     BOOLEAN NOT NULL DEFAULT true,
    config      JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE gratia.background_jobs (
    id           BIGSERIAL PRIMARY KEY,
    kind         TEXT NOT NULL,
    args         JSONB NOT NULL DEFAULT '{}',
    status       TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'running', 'completed', 'failed')),
    attempts     INT NOT NULL DEFAULT 0,
    max_attempts INT NOT NULL DEFAULT 3,
    last_error   TEXT,
    scheduled_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    started_at   TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.background_jobs (status, scheduled_at);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.background_jobs;
DROP TABLE IF EXISTS gratia.mcp_servers;
DROP TABLE IF EXISTS gratia.agent_tools;
DROP TABLE IF EXISTS gratia.tools;
DROP TABLE IF EXISTS gratia.data_retrievers;
-- +goose StatementEnd
