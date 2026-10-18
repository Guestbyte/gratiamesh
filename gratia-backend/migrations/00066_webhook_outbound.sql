-- +goose Up
-- +goose StatementBegin
-- Outbound webhook subscriptions (platform events → signed HTTP POST).
-- See docs/WEBHOOKS_PLAN.md §7.2.

CREATE TABLE IF NOT EXISTS gratia.webhook_subscriptions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL UNIQUE,
    description     TEXT NOT NULL DEFAULT '',
    target_url      TEXT NOT NULL,
    secret_hash     TEXT NOT NULL,
    secret_enc      BYTEA NOT NULL,
    secret_prefix   TEXT NOT NULL,
    events          TEXT[] NOT NULL,
    filters         JSONB NOT NULL DEFAULT '{}',
    enabled         BOOLEAN NOT NULL DEFAULT true,
    max_attempts    INT NOT NULL DEFAULT 8 CHECK (max_attempts >= 1 AND max_attempts <= 32),
    created_by      UUID REFERENCES gratia.users(id),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gratia.webhook_outbound_deliveries (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    subscription_id  UUID NOT NULL REFERENCES gratia.webhook_subscriptions(id) ON DELETE CASCADE,
    event_type       TEXT NOT NULL,
    event_id         TEXT NOT NULL,
    payload          JSONB NOT NULL,
    status           TEXT NOT NULL DEFAULT 'pending'
                     CHECK (status IN ('pending', 'delivering', 'succeeded', 'failed', 'dead')),
    attempt_count    INT NOT NULL DEFAULT 0,
    next_attempt_at  TIMESTAMPTZ,
    last_http_status INT,
    last_error       TEXT,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    completed_at     TIMESTAMPTZ,
    UNIQUE (subscription_id, event_type, event_id)
);

CREATE INDEX IF NOT EXISTS webhook_outbound_deliveries_sub_created_idx
    ON gratia.webhook_outbound_deliveries (subscription_id, created_at DESC);

CREATE INDEX IF NOT EXISTS webhook_outbound_deliveries_pending_idx
    ON gratia.webhook_outbound_deliveries (next_attempt_at)
    WHERE status IN ('pending', 'failed');

CREATE INDEX IF NOT EXISTS webhook_subscriptions_enabled_idx
    ON gratia.webhook_subscriptions (enabled)
    WHERE enabled = true;

COMMENT ON COLUMN gratia.webhook_subscriptions.secret_enc IS
    'AES-256-GCM sealed signing secret (same layout as webhook_triggers).';
COMMENT ON COLUMN gratia.webhook_subscriptions.filters IS
    'Optional JSON filters, e.g. {"agent_id":"uuid","knowledge_id":"uuid"}.';

INSERT INTO gratia.background_job_kind_policy (kind, description) VALUES
    ('WebhookDeliveryJob', 'Signed outbound webhook HTTP delivery')
ON CONFLICT (kind) DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.background_job_kind_policy WHERE kind = 'WebhookDeliveryJob';

DROP INDEX IF EXISTS gratia.webhook_subscriptions_enabled_idx;
DROP INDEX IF EXISTS gratia.webhook_outbound_deliveries_pending_idx;
DROP INDEX IF EXISTS gratia.webhook_outbound_deliveries_sub_created_idx;
DROP TABLE IF EXISTS gratia.webhook_outbound_deliveries;
DROP TABLE IF EXISTS gratia.webhook_subscriptions;
-- +goose StatementEnd
