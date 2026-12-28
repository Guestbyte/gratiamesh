-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS sandbox_config JSONB NOT NULL DEFAULT '{"enabled":false}'::jsonb;

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS agent_sandbox_settings JSONB NOT NULL DEFAULT '{"enabled":false}'::jsonb;

CREATE TABLE IF NOT EXISTS gratia.agent_sandbox_sessions (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    chat_session_id UUID NOT NULL REFERENCES gratia.chat_sessions(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    agent_id UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    agent_version INT NOT NULL DEFAULT 1,
    config_snapshot JSONB NOT NULL DEFAULT '{}'::jsonb,
    runtime TEXT NOT NULL CHECK (runtime IN ('docker','kubernetes')),
    runtime_id TEXT,
    slot INT,
    status TEXT NOT NULL CHECK (status IN
        ('queued','creating','ready','running','closing','closed','failed')),
    data_manifest JSONB NOT NULL DEFAULT '[]'::jsonb,
    commands JSONB NOT NULL DEFAULT '[]'::jsonb,
    cancel_requested BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_active_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL,
    closed_at TIMESTAMPTZ,
    close_reason TEXT
);

CREATE UNIQUE INDEX IF NOT EXISTS agent_sandbox_one_active_chat
    ON gratia.agent_sandbox_sessions(chat_session_id)
    WHERE status IN ('queued','creating','ready','running','closing');

CREATE INDEX IF NOT EXISTS agent_sandbox_sessions_user_status_idx
    ON gratia.agent_sandbox_sessions(user_id, status);

CREATE INDEX IF NOT EXISTS agent_sandbox_sessions_agent_status_idx
    ON gratia.agent_sandbox_sessions(agent_id, status);

CREATE TABLE IF NOT EXISTS gratia.agent_sandbox_artifacts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    sandbox_session_id UUID REFERENCES gratia.agent_sandbox_sessions(id) ON DELETE SET NULL,
    chat_session_id UUID NOT NULL REFERENCES gratia.chat_sessions(id) ON DELETE CASCADE,
    user_id UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    run_id UUID NOT NULL,
    tool_call_id TEXT NOT NULL,
    message_id UUID REFERENCES gratia.chat_messages(id) ON DELETE SET NULL,
    file_name TEXT NOT NULL,
    version INT NOT NULL,
    content_type TEXT NOT NULL,
    size_bytes BIGINT NOT NULL,
    sha256 TEXT NOT NULL,
    storage_key TEXT NOT NULL UNIQUE,
    sources JSONB NOT NULL DEFAULT '[]'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at TIMESTAMPTZ NOT NULL DEFAULT now() + interval '30 days',
    UNIQUE (chat_session_id, file_name, version),
    UNIQUE (run_id, tool_call_id)
);

CREATE INDEX IF NOT EXISTS agent_sandbox_artifacts_chat_idx
    ON gratia.agent_sandbox_artifacts(chat_session_id, created_at DESC);

CREATE INDEX IF NOT EXISTS agent_sandbox_artifacts_expires_idx
    ON gratia.agent_sandbox_artifacts(expires_at);

INSERT INTO gratia.permissions (code, description, assignable_to) VALUES
    ('sandboxes.agent_enable', 'Enable or expand Linux workspace sandbox configuration on agents', 'user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('superadmin', 'admin') AND r.is_system AND p.code = 'sandboxes.agent_enable'
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.role_permissions
WHERE permission_id IN (SELECT id FROM gratia.permissions WHERE code = 'sandboxes.agent_enable');
DELETE FROM gratia.permissions WHERE code = 'sandboxes.agent_enable';

DROP TABLE IF EXISTS gratia.agent_sandbox_artifacts;
DROP TABLE IF EXISTS gratia.agent_sandbox_sessions;
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS agent_sandbox_settings;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS sandbox_config;
-- +goose StatementEnd
