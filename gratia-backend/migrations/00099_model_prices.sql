-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS model_prices JSONB NOT NULL DEFAULT '{}'::jsonb;
-- Empty by design: operators must enter provider/model rates from an explicit
-- source; these values are not synchronized from providers or treated as current.
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS model_prices;
-- +goose StatementEnd
