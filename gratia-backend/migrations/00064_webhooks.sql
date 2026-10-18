-- +goose Up
-- +goose StatementBegin
-- Inbound webhook triggers (HMAC → async agent run). See docs/WEBHOOKS_PLAN.md §4.1.
-- Secret at rest: AES-GCM ciphertext in secret_enc (HMAC needs plaintext);
-- secret_hash is SHA-256 hex for audit/integrity (same display pattern as sl_*).

CREATE TABLE IF NOT EXISTS gratia.webhook_triggers (
    id                    UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name                  TEXT NOT NULL,
    description           TEXT NOT NULL DEFAULT '',
    secret_hash           TEXT NOT NULL,
    secret_enc            BYTEA NOT NULL,
    secret_prefix         TEXT NOT NULL,
    agent_id              UUID NOT NULL REFERENCES gratia.agents(id),
    action_type           TEXT NOT NULL DEFAULT 'agent_prompt'
                          CHECK (action_type IN ('agent_prompt', 'agent_command', 'tool_invoke')),
    message_template      TEXT NOT NULL DEFAULT '{{body}}',
    action_config         JSONB NOT NULL DEFAULT '{}',
    enabled               BOOLEAN NOT NULL DEFAULT true,
    max_body_bytes        INT NOT NULL DEFAULT 262144,
    rate_limit_per_minute INT NOT NULL DEFAULT 60,
    ip_allowlist          INET[] NULL,
    created_by            UUID REFERENCES gratia.users(id),
    created_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at            TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (name)
);

CREATE TABLE IF NOT EXISTS gratia.webhook_deliveries (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    trigger_id       UUID NOT NULL REFERENCES gratia.webhook_triggers(id) ON DELETE CASCADE,
    idempotency_key  TEXT NOT NULL,
    status           TEXT NOT NULL DEFAULT 'accepted'
                     CHECK (status IN ('accepted', 'rejected', 'running', 'succeeded', 'failed')),
    http_status      INT,
    request_headers  JSONB NOT NULL DEFAULT '{}',
    request_body     BYTEA,
    error_message    TEXT,
    agent_run_id     UUID,
    received_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at     TIMESTAMPTZ,
    UNIQUE (trigger_id, idempotency_key)
);

CREATE INDEX IF NOT EXISTS webhook_deliveries_trigger_received_idx
    ON gratia.webhook_deliveries (trigger_id, received_at DESC);

CREATE INDEX IF NOT EXISTS webhook_triggers_agent_id_idx
    ON gratia.webhook_triggers (agent_id);

COMMENT ON COLUMN gratia.webhook_triggers.secret_enc IS
    'AES-256-GCM sealed webhook signing secret (HMAC verify); not hash-only.';
COMMENT ON COLUMN gratia.webhook_triggers.secret_hash IS
    'SHA-256 hex of plaintext secret for audit/integrity.';
COMMENT ON COLUMN gratia.webhook_triggers.secret_prefix IS
    'Public prefix for UI (e.g. whsec_ab12…).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.webhook_triggers_agent_id_idx;
DROP INDEX IF EXISTS gratia.webhook_deliveries_trigger_received_idx;
DROP TABLE IF EXISTS gratia.webhook_deliveries;
DROP TABLE IF EXISTS gratia.webhook_triggers;
-- +goose StatementEnd
