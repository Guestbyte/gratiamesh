-- +goose Up
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS eval_hard_gate_enabled BOOLEAN NOT NULL DEFAULT false;

COMMENT ON COLUMN gratia.app_settings.eval_hard_gate_enabled IS
    'When true, agent Update is blocked (409) if linked eval suite latest run fails soft-gate thresholds.';

-- +goose Down
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS eval_hard_gate_enabled;
