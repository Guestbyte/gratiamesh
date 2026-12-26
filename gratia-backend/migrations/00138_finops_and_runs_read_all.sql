-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.agents
    ADD COLUMN cost_center TEXT NOT NULL DEFAULT '';
COMMENT ON COLUMN gratia.agents.cost_center IS
    'Informational FinOps reporting label only. Never used for RBAC or security.';

-- run_id has no FK: synchronous runs generate IDs that are not always persisted,
-- and cost history must survive agent run retention.
ALTER TABLE gratia.usage_log
    ADD COLUMN run_id UUID,
    ADD COLUMN cost_center TEXT;
CREATE INDEX usage_log_run_id_idx ON gratia.usage_log (run_id) WHERE run_id IS NOT NULL;
CREATE INDEX usage_log_cost_center_created_at_idx ON gratia.usage_log (cost_center, created_at DESC) WHERE cost_center IS NOT NULL;

-- The Responses API already wrote these sources; the old check silently dropped its usage.
ALTER TABLE gratia.usage_log DROP CONSTRAINT IF EXISTS usage_log_source_check;
ALTER TABLE gratia.usage_log ADD CONSTRAINT usage_log_source_check
    CHECK (source IN ('raw', 'session', 'agent', 'eval', 'responses', 'responses_agent'));

INSERT INTO gratia.permissions (code, description, assignable_to) VALUES
    ('runs.read_all', 'View agent runs and traces of all users (audited)', 'user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('superadmin', 'admin') AND r.is_system AND p.code = 'runs.read_all'
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.role_permissions
WHERE permission_id IN (SELECT id FROM gratia.permissions WHERE code = 'runs.read_all');
DELETE FROM gratia.permissions WHERE code = 'runs.read_all';

-- Preserve usage rows on rollback by mapping Responses sources to the old equivalents.
UPDATE gratia.usage_log SET source = 'raw' WHERE source = 'responses';
UPDATE gratia.usage_log SET source = 'agent' WHERE source = 'responses_agent';
ALTER TABLE gratia.usage_log DROP CONSTRAINT IF EXISTS usage_log_source_check;
ALTER TABLE gratia.usage_log ADD CONSTRAINT usage_log_source_check
    CHECK (source IN ('raw', 'session', 'agent', 'eval'));

DROP INDEX IF EXISTS gratia.usage_log_cost_center_created_at_idx;
DROP INDEX IF EXISTS gratia.usage_log_run_id_idx;
ALTER TABLE gratia.usage_log DROP COLUMN IF EXISTS cost_center, DROP COLUMN IF EXISTS run_id;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS cost_center;
-- +goose StatementEnd
