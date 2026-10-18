-- +goose Up
-- R3: persisted global agent-run kill switch and Bifrost breaker policy.
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS runtime_config JSONB NOT NULL DEFAULT '{"enabled":true}'::jsonb,
    ADD COLUMN IF NOT EXISTS bifrost_breaker_config JSONB NOT NULL DEFAULT '{"enabled":true,"failure_threshold":5,"open_timeout_seconds":30}'::jsonb;

COMMENT ON COLUMN gratia.app_settings.runtime_config IS
    'Global agent execution switch. enabled defaults true for upgrade compatibility; DB errors fail closed.';
COMMENT ON COLUMN gratia.app_settings.bifrost_breaker_config IS
    'Bifrost circuit breaker policy; enabled by default with a 5-failure threshold and 30-second recovery window.';

-- +goose Down
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS bifrost_breaker_config,
    DROP COLUMN IF EXISTS runtime_config;
