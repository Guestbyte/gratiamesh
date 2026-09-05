-- +goose Up
-- +goose StatementBegin
-- Platform alerts MVP (docs/PLAN_ALERTS.md phases 0–2a): SMTP channel + firings + suite notify + FinOps warn %.

CREATE TABLE IF NOT EXISTS gratia.alert_firings (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    kind            VARCHAR(64) NOT NULL,
    severity        VARCHAR(16) NOT NULL DEFAULT 'warning'
                    CHECK (severity IN ('info', 'warning', 'critical')),
    resource_type   VARCHAR(64) NOT NULL DEFAULT '',
    resource_id     VARCHAR(64) NOT NULL DEFAULT '',
    dedupe_key      VARCHAR(255) NOT NULL,
    status          VARCHAR(16) NOT NULL DEFAULT 'pending'
                    CHECK (status IN ('pending', 'sent', 'skipped', 'failed')),
    skip_reason     TEXT NOT NULL DEFAULT '',
    channel         VARCHAR(16) NOT NULL DEFAULT 'smtp',
    recipients      JSONB NOT NULL DEFAULT '[]'::jsonb,
    payload         JSONB NOT NULL DEFAULT '{}'::jsonb,
    error_message   TEXT NOT NULL DEFAULT '',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    sent_at         TIMESTAMPTZ
);

CREATE UNIQUE INDEX IF NOT EXISTS alert_firings_dedupe_uidx
    ON gratia.alert_firings (dedupe_key);

CREATE INDEX IF NOT EXISTS alert_firings_created_at_idx
    ON gratia.alert_firings (created_at DESC);

CREATE INDEX IF NOT EXISTS alert_firings_kind_created_idx
    ON gratia.alert_firings (kind, created_at DESC);

CREATE INDEX IF NOT EXISTS alert_firings_resource_idx
    ON gratia.alert_firings (resource_type, resource_id, created_at DESC);

COMMENT ON TABLE gratia.alert_firings IS
    'Human notification firings (SMTP/Slack). Separate from outbound webhooks.';

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS smtp_host TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS smtp_port INT NOT NULL DEFAULT 587,
    ADD COLUMN IF NOT EXISTS smtp_tls BOOLEAN NOT NULL DEFAULT true,
    ADD COLUMN IF NOT EXISTS smtp_from TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS smtp_username TEXT NOT NULL DEFAULT '',
    ADD COLUMN IF NOT EXISTS smtp_password_enc BYTEA,
    ADD COLUMN IF NOT EXISTS token_quota_warn_percent INT NOT NULL DEFAULT 80,
    ADD COLUMN IF NOT EXISTS alert_default_recipients JSONB NOT NULL DEFAULT '{"roles":["admin"],"emails":[]}'::jsonb;

COMMENT ON COLUMN gratia.app_settings.smtp_password_enc IS
    'AES-GCM sealed SMTP password (same key material as webhook secrets).';
COMMENT ON COLUMN gratia.app_settings.token_quota_warn_percent IS
    'Soft-warn threshold as % of period quota (FinOps 2a). Hard block remains 100%.';
COMMENT ON COLUMN gratia.app_settings.alert_default_recipients IS
    'Default hybrid recipients {roles:[], emails:[]} for FinOps soft-warn.';

ALTER TABLE gratia.eval_suites
    ADD COLUMN IF NOT EXISTS notify JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN gratia.eval_suites.notify IS
    'A-EVAL notify config: enabled, on_threshold, on_regression, schedule_only, roles, emails.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.eval_suites DROP COLUMN IF EXISTS notify;
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS smtp_host,
    DROP COLUMN IF EXISTS smtp_port,
    DROP COLUMN IF EXISTS smtp_tls,
    DROP COLUMN IF EXISTS smtp_from,
    DROP COLUMN IF EXISTS smtp_username,
    DROP COLUMN IF EXISTS smtp_password_enc,
    DROP COLUMN IF EXISTS token_quota_warn_percent,
    DROP COLUMN IF EXISTS alert_default_recipients;
DROP TABLE IF EXISTS gratia.alert_firings;
-- +goose StatementEnd
