-- +goose Up
-- +goose StatementBegin
-- Store sync tool_invoke results on deliveries (WEBHOOKS 1b / PLAN_TOOL_EXTERNAL_ACCESS fase 2).
ALTER TABLE gratia.webhook_deliveries
    ADD COLUMN IF NOT EXISTS result_text TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.webhook_deliveries
    DROP COLUMN IF EXISTS result_text;
-- +goose StatementEnd
