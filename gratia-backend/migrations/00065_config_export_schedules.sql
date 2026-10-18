-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.config_export_schedules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    -- Presets: 15m | 1h | 6h | 24h (same vocabulary as knowledge sync_schedule).
    schedule_preset TEXT NOT NULL
                    CHECK (schedule_preset IN ('15m', '1h', '6h', '24h')),
    secrets_mode    TEXT NOT NULL DEFAULT 'omit'
                    CHECK (secrets_mode IN ('omit', 'encrypted_payload')),
    scope           JSONB NOT NULL DEFAULT '{}'::jsonb,
    -- Optional mirror: {"datasource_name":"…","prefix":"gratiamesh/exports/"}
    mirror          JSONB NOT NULL DEFAULT '{}'::jsonb,
    next_run_at     TIMESTAMPTZ,
    last_run_at     TIMESTAMPTZ,
    last_export_id  UUID REFERENCES gratia.config_exports(id) ON DELETE SET NULL,
    last_error      TEXT,
    actor_user_id   UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS config_export_schedules_due_idx
    ON gratia.config_export_schedules (enabled, next_run_at)
    WHERE enabled = true;

CREATE INDEX IF NOT EXISTS config_export_schedules_created_idx
    ON gratia.config_export_schedules (created_at DESC);

COMMENT ON TABLE gratia.config_export_schedules IS
    'Recurring config definition exports. See docs/CONFIG_IMPORT_EXPORT_PLAN.md §6.3.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.config_export_schedules;
-- +goose StatementEnd
