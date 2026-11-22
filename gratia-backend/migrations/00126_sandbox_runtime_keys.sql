-- +goose Up
-- +goose StatementBegin
-- Per-sandbox runtime identity (sb_*) for MCP snapshot/MCP auth + sandbox-runtime helpers.

ALTER TABLE gratia.sandboxes
    ADD COLUMN IF NOT EXISTS runtime_key_hash TEXT,
    ADD COLUMN IF NOT EXISTS runtime_key_prefix TEXT,
    ADD COLUMN IF NOT EXISTS runtime_key_enc BYTEA,
    ADD COLUMN IF NOT EXISTS runtime_key_rotated_at TIMESTAMPTZ;

CREATE UNIQUE INDEX IF NOT EXISTS sandboxes_runtime_key_hash_uidx
    ON gratia.sandboxes (runtime_key_hash)
    WHERE runtime_key_hash IS NOT NULL;

COMMENT ON COLUMN gratia.sandboxes.runtime_key_hash IS 'SHA-256 of sb_* sandbox runtime key';
COMMENT ON COLUMN gratia.sandboxes.runtime_key_enc IS 'Encrypted sb_* plaintext (cryptoenvelope) for API→MCP outbound';

CREATE OR REPLACE VIEW gratia_metrics.v_sandbox_helper_calls_daily AS
SELECT
    date_trunc('day', created_at)::date AS day,
    COALESCE(detail->>'kind', 'unknown') AS kind,
    COALESCE(detail->>'result', 'unknown') AS result,
    COUNT(*)::bigint AS calls
FROM gratia.audit_events
WHERE action = 'sandbox.runtime.invoke'
GROUP BY 1, 2, 3;

COMMENT ON VIEW gratia_metrics.v_sandbox_helper_calls_daily IS
  'Daily sandbox-runtime helper invokes from audit_events';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'gratiamesh_grafana') THEN
        GRANT SELECT ON gratia_metrics.v_sandbox_helper_calls_daily TO gratiamesh_grafana;
    END IF;
END $$;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS gratia_metrics.v_sandbox_helper_calls_daily;
DROP INDEX IF EXISTS gratia.sandboxes_runtime_key_hash_uidx;
ALTER TABLE gratia.sandboxes
    DROP COLUMN IF EXISTS runtime_key_rotated_at,
    DROP COLUMN IF EXISTS runtime_key_enc,
    DROP COLUMN IF EXISTS runtime_key_prefix,
    DROP COLUMN IF EXISTS runtime_key_hash;
-- +goose StatementEnd
