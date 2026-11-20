-- +goose Up
-- +goose StatementBegin

-- Durable HITL: checkpoint + operator reason; park runs as waiting_approval.
ALTER TABLE gratia.hitl_requests
    ADD COLUMN IF NOT EXISTS checkpoint JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS decision_reason TEXT NOT NULL DEFAULT '';

COMMENT ON COLUMN gratia.hitl_requests.checkpoint IS
    'Canonical tool-call args and resume metadata. Not exposed in list preview.';
COMMENT ON COLUMN gratia.hitl_requests.decision_reason IS
    'Optional operator note passed to the model and audit.';
COMMENT ON TABLE gratia.hitl_requests IS
    'Durable tool approvals. Runs park until approved/rejected/expired; ResumeHITLJob continues.';

ALTER TABLE gratia.agent_runs
    ADD COLUMN IF NOT EXISTS hitl_resume JSONB;

COMMENT ON COLUMN gratia.agent_runs.hitl_resume IS
    'Serialized graph pause state for ResumeHITLJob (assistant tool_calls + early results).';

ALTER TABLE gratia.agent_runs DROP CONSTRAINT IF EXISTS agent_runs_status_check;
ALTER TABLE gratia.agent_runs
    ADD CONSTRAINT agent_runs_status_check
    CHECK (status IN ('pending', 'running', 'waiting_approval', 'completed', 'failed', 'cancelled'));

INSERT INTO gratia.permissions (code, description, assignable_to) VALUES
    ('hitl.decide', 'Approve or reject pending tool-call HITL requests', 'user'),
    ('hitl.read', 'List pending tool-call HITL requests', 'user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('superadmin', 'admin', 'developer')
  AND p.code IN ('hitl.decide', 'hitl.read')
ON CONFLICT DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('analyst', 'readonly') AND p.code = 'hitl.read'
ON CONFLICT DO NOTHING;

CREATE OR REPLACE VIEW gratia_metrics.v_hitl_pending AS
SELECT
    COUNT(*) FILTER (WHERE status = 'pending' AND expires_at > now())::bigint AS pending,
    COUNT(*) FILTER (WHERE status = 'approved' AND decided_at > now() - interval '24 hours')::bigint AS approved_24h,
    COUNT(*) FILTER (WHERE status = 'rejected' AND decided_at > now() - interval '24 hours')::bigint AS rejected_24h,
    COUNT(*) FILTER (WHERE status = 'expired' AND COALESCE(decided_at, expires_at) > now() - interval '24 hours')::bigint AS expired_24h
FROM gratia.hitl_requests;

COMMENT ON VIEW gratia_metrics.v_hitl_pending IS
    'HITL durable queue depth and 24h decision counts for Grafana.';

DO $$
BEGIN
    IF EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'gratiamesh_grafana') THEN
        GRANT SELECT ON gratia_metrics.v_hitl_pending TO gratiamesh_grafana;
    END IF;
END $$;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP VIEW IF EXISTS gratia_metrics.v_hitl_pending;

DELETE FROM gratia.role_permissions
WHERE permission_id IN (SELECT id FROM gratia.permissions WHERE code IN ('hitl.decide', 'hitl.read'));
DELETE FROM gratia.permissions WHERE code IN ('hitl.decide', 'hitl.read');

ALTER TABLE gratia.agent_runs DROP CONSTRAINT IF EXISTS agent_runs_status_check;
ALTER TABLE gratia.agent_runs
    ADD CONSTRAINT agent_runs_status_check
    CHECK (status IN ('pending', 'running', 'completed', 'failed', 'cancelled'));

ALTER TABLE gratia.agent_runs DROP COLUMN IF EXISTS hitl_resume;

ALTER TABLE gratia.hitl_requests
    DROP COLUMN IF EXISTS checkpoint,
    DROP COLUMN IF EXISTS decision_reason;

COMMENT ON TABLE gratia.hitl_requests IS
    'In-flight tool approvals. The agent run polls until approved, rejected, or expired.';

-- +goose StatementEnd
