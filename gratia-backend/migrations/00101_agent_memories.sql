-- +goose Up
-- +goose StatementBegin
CREATE TABLE gratia.agent_memories (
    id                   UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    slug                 TEXT NOT NULL UNIQUE,
    name                 TEXT NOT NULL,
    description          TEXT NOT NULL DEFAULT '',
    write_budget_per_run INT NOT NULL DEFAULT 5 CHECK (write_budget_per_run >= 0),
    status               TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'ready', 'failed', 'deleting')),
    backend_workspace    TEXT NOT NULL DEFAULT 'default',
    backend_project      TEXT,
    last_error           TEXT,
    created_at           TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at           TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.agent_memories (status);

CREATE TABLE gratia.agent_memory_members (
    memory_id  UUID NOT NULL REFERENCES gratia.agent_memories(id) ON DELETE CASCADE,
    agent_id   UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    access     TEXT NOT NULL CHECK (access IN ('read', 'write')),
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (memory_id, agent_id)
);

CREATE INDEX ON gratia.agent_memory_members (agent_id);

CREATE TABLE gratia.agent_memory_credentials (
    agent_id      UUID PRIMARY KEY REFERENCES gratia.agents(id) ON DELETE CASCADE,
    principal     TEXT NOT NULL,
    api_key_enc   BYTEA NOT NULL,
    status        TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending', 'ready', 'failed', 'revoked')),
    last_error    TEXT,
    rotated_at    TIMESTAMPTZ,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at    TIMESTAMPTZ NOT NULL DEFAULT now()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.agent_memory_credentials;
DROP TABLE IF EXISTS gratia.agent_memory_members;
DROP TABLE IF EXISTS gratia.agent_memories;
-- +goose StatementEnd
