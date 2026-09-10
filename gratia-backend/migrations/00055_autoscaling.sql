-- +goose Up
-- +goose StatementBegin
-- Internal autoscaler (docs/PLAN_INTERNAL_AUTOSCALER.md phases 0–1).

ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS autoscaling_config JSONB NOT NULL DEFAULT '{
      "enabled": false,
      "dry_run": true,
      "poll_interval_sec": 30,
      "cooldown_sec": 120,
      "scale_down_stabilization_sec": 300,
      "scale_up_step": 1,
      "scale_down_step": 1,
      "worker": {
        "enabled": true,
        "min_replicas": 1,
        "max_replicas": 5,
        "target_jobs_per_replica": 2,
        "oldest_pending_age_sec": 120,
        "scale_up_cpu_percent": 80,
        "deployment_name": ""
      }
    }'::jsonb;

COMMENT ON COLUMN gratia.app_settings.autoscaling_config IS
    'Internal autoscaler policy (JSON). See docs/PLAN_INTERNAL_AUTOSCALER.md. Default off + dry_run.';

CREATE TABLE IF NOT EXISTS gratia.autoscaling_events (
    id                BIGSERIAL PRIMARY KEY,
    target_type       TEXT NOT NULL CHECK (target_type IN ('api', 'worker', 'sandbox')),
    target_id         UUID,
    target_name       TEXT NOT NULL,
    observed          JSONB NOT NULL DEFAULT '{}'::jsonb,
    previous_replicas INT,
    desired_replicas  INT NOT NULL,
    applied_replicas  INT,
    reason            TEXT NOT NULL,
    dry_run           BOOLEAN NOT NULL DEFAULT false,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS idx_autoscaling_events_created
    ON gratia.autoscaling_events (created_at DESC);
CREATE INDEX IF NOT EXISTS idx_autoscaling_events_target
    ON gratia.autoscaling_events (target_type, target_name, created_at DESC);

COMMENT ON TABLE gratia.autoscaling_events IS
    'Audit trail for internal autoscaler decisions (dry-run and applied).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.autoscaling_events;
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS autoscaling_config;
-- +goose StatementEnd
