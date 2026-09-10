-- +goose Up
-- +goose StatementBegin
-- Eval suite schedule next_run_at (Épica 4). Presets: 15m|1h|6h|24h in schedule_cron.

ALTER TABLE gratia.eval_suites
    ADD COLUMN IF NOT EXISTS next_run_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS eval_suites_schedule_due_idx
    ON gratia.eval_suites (next_run_at)
    WHERE schedule_enabled = true AND next_run_at IS NOT NULL;

COMMENT ON COLUMN gratia.eval_suites.schedule_cron IS
    'Schedule preset (15m|1h|6h|24h). Named cron historically; MVP uses duration presets.';
COMMENT ON COLUMN gratia.eval_suites.next_run_at IS
    'Next scheduled eval run; advanced by the schedule ticker after enqueue.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.eval_suites_schedule_due_idx;
ALTER TABLE gratia.eval_suites DROP COLUMN IF EXISTS next_run_at;
-- +goose StatementEnd
