-- +goose Up
-- Data-product gap closure (docs/PLAN_DATA_PRODUCT_GAP.md): W1 consumption policy,
-- W3 opt-in bind gate, W4 fail-closed materialize. All defaults keep today's behaviour.

-- +goose StatementBegin
ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS consumption_policy TEXT NOT NULL DEFAULT 'warn'
        CHECK (consumption_policy IN ('warn', 'refuse')),
    ADD COLUMN IF NOT EXISTS fail_closed BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS last_materialize JSONB;

COMMENT ON COLUMN gratia.data_products.consumption_policy IS
    'Agent runtime when validation_status=failed: warn (default) or refuse (tools return data_contract_failed).';
COMMENT ON COLUMN gratia.data_products.fail_closed IS
    'When true, MaterializeRecordsJob errors when any document fails the attribute schema.';
COMMENT ON COLUMN gratia.data_products.last_materialize IS
    'Last MaterializeRecordsJob summary: {at, ok, fail, skipped, fail_closed}.';

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS data_product_bind_requires_passed BOOLEAN NOT NULL DEFAULT false;

COMMENT ON COLUMN gratia.app_settings.data_product_bind_requires_passed IS
    'When true, binding a data product with validation_status=failed to an agent is rejected.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS data_product_bind_requires_passed;
ALTER TABLE gratia.data_products
    DROP COLUMN IF EXISTS last_materialize,
    DROP COLUMN IF EXISTS fail_closed,
    DROP COLUMN IF EXISTS consumption_policy;
-- +goose StatementEnd
