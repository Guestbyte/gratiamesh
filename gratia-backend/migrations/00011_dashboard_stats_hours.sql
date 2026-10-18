-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.app_settings ADD COLUMN IF NOT EXISTS dashboard_stats_hours INT NOT NULL DEFAULT 24 CHECK (dashboard_stats_hours >= 1 AND dashboard_stats_hours <= 720);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings DROP COLUMN IF EXISTS dashboard_stats_hours;
-- +goose StatementEnd
