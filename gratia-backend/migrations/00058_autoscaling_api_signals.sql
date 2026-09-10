-- +goose Up
-- +goose StatementBegin
-- Phase 3 API autoscaler: live HTTP signal snapshot flushed by API pods.
CREATE TABLE IF NOT EXISTS gratia.autoscaling_live_signals (
    target_type TEXT PRIMARY KEY CHECK (target_type IN ('api')),
    observed    JSONB NOT NULL DEFAULT '{}'::jsonb,
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

COMMENT ON TABLE gratia.autoscaling_live_signals IS
    'Latest in-process HTTP load snapshot for the internal API autoscaler (PLAN_INTERNAL_AUTOSCALER phase 3).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.autoscaling_live_signals;
-- +goose StatementEnd
