-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.agent_sandbox_snapshots (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    network_mode TEXT NOT NULL DEFAULT 'none' CHECK (network_mode IN ('none','internet')),
    storage_key TEXT NOT NULL UNIQUE,
    size_bytes BIGINT NOT NULL DEFAULT 0,
    sha256 TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_used_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT now() + interval '30 days',
    UNIQUE (agent_id, user_id)
);

CREATE INDEX IF NOT EXISTS agent_sandbox_snapshots_expires_idx
    ON gratia.agent_sandbox_snapshots(expires_at);

CREATE INDEX IF NOT EXISTS agent_sandbox_snapshots_user_idx
    ON gratia.agent_sandbox_snapshots(user_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.agent_sandbox_snapshots;
-- +goose StatementEnd
