-- +goose Up
-- +goose StatementBegin
-- Allow fail_on_conflict strategy for config imports (API contract P2).

ALTER TABLE gratia.config_imports
    DROP CONSTRAINT IF EXISTS config_imports_strategy_check;

ALTER TABLE gratia.config_imports
    ADD CONSTRAINT config_imports_strategy_check
    CHECK (strategy IN ('merge', 'fail_on_conflict'));

COMMENT ON COLUMN gratia.config_imports.strategy IS
  'merge = upsert existing; fail_on_conflict = refuse apply when any resource already exists (plan.update nonempty).';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE gratia.config_imports SET strategy = 'merge' WHERE strategy <> 'merge';
ALTER TABLE gratia.config_imports DROP CONSTRAINT IF EXISTS config_imports_strategy_check;
ALTER TABLE gratia.config_imports
    ADD CONSTRAINT config_imports_strategy_check CHECK (strategy IN ('merge'));
-- +goose StatementEnd
