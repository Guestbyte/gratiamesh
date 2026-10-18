-- +goose Up
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS eval_operational_config JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN gratia.app_settings.eval_operational_config IS
    'Global eval caps: max_cost_usd_per_run, max_concurrency (optional hard ceilings).';

-- +goose Down
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS eval_operational_config;
