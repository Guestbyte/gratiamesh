-- +goose Up
-- +goose StatementBegin

ALTER TABLE gratia.resource_acl
    DROP CONSTRAINT IF EXISTS resource_acl_resource_type_check;
ALTER TABLE gratia.resource_acl
    ADD CONSTRAINT resource_acl_resource_type_check
    CHECK (resource_type IN ('agent', 'knowledge', 'data_product'));

ALTER TABLE gratia.resource_acl
    ADD COLUMN IF NOT EXISTS access_level TEXT NOT NULL DEFAULT 'read';
ALTER TABLE gratia.resource_acl
    DROP CONSTRAINT IF EXISTS resource_acl_access_level_check;
ALTER TABLE gratia.resource_acl
    ADD CONSTRAINT resource_acl_access_level_check
    CHECK (access_level IN ('read', 'write'));

ALTER TABLE gratia.eval_runs
    ADD COLUMN IF NOT EXISTS run_as_user_id UUID REFERENCES gratia.users(id) ON DELETE SET NULL;

COMMENT ON COLUMN gratia.resource_acl.access_level IS
    'Access level granted by this allow-list entry: read (default) or write (implies read).';
COMMENT ON COLUMN gratia.eval_runs.run_as_user_id IS
    'Optional user impersonated during eval execution instead of created_by (for RBAC verification).';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.eval_runs DROP COLUMN IF EXISTS run_as_user_id;
ALTER TABLE gratia.resource_acl DROP CONSTRAINT IF EXISTS resource_acl_access_level_check;
ALTER TABLE gratia.resource_acl DROP COLUMN IF EXISTS access_level;
DELETE FROM gratia.resource_acl WHERE resource_type = 'data_product';
ALTER TABLE gratia.resource_acl DROP CONSTRAINT IF EXISTS resource_acl_resource_type_check;
ALTER TABLE gratia.resource_acl
    ADD CONSTRAINT resource_acl_resource_type_check
    CHECK (resource_type IN ('agent', 'knowledge'));
-- +goose StatementEnd
