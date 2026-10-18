-- +goose Up
-- +goose StatementBegin
-- Alert rules (PLAN_ALERTS D2/D5): toggle + tune the fixed system packs
-- (Knowledge/Security/Reliability) without adding a generic rule builder.
--
-- alert_rules JSONB shape (defaults in internal/alerts/rules.go are opt-in:
-- enabled=false until an override turns a rule on):
-- {
--   "knowledge.reindex.failed": { "enabled": true, "severity": "warning" },
--   "auth.login.failed_burst":  { "enabled": true, "window_min": 10, "threshold": 5, "severity": "critical" },
--   "rbac.denied_digest":       { "enabled": true, "window_min": 30, "threshold": 10, "severity": "warning" },
--   "agent_run.failed":         { "enabled": true, "severity": "warning" },
--   ...
-- }

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS alert_rules JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN gratia.app_settings.alert_rules IS
    'Per-pack alert rule overrides: enabled toggles and tunable params. Empty {} = all packs disabled (opt-in system defaults).';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS alert_rules;
-- +goose StatementEnd