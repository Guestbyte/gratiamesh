-- +goose Up
-- +goose StatementBegin
-- Eval Dataset product (Épica 0). Suites/runs land in later migrations.
-- See docs/PLAN_AGENT_EVALUATION.md §4.3 / §9.1.

CREATE TABLE IF NOT EXISTS gratia.eval_datasets (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        VARCHAR(128) NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_by  UUID NOT NULL REFERENCES gratia.users(id),
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT eval_datasets_name_unique UNIQUE (name)
);

CREATE INDEX IF NOT EXISTS eval_datasets_created_at_idx
    ON gratia.eval_datasets (created_at DESC);

CREATE TABLE IF NOT EXISTS gratia.eval_dataset_versions (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    dataset_id    UUID NOT NULL REFERENCES gratia.eval_datasets(id) ON DELETE CASCADE,
    version       INT NOT NULL,
    stage         VARCHAR(16) NOT NULL DEFAULT 'curated'
                  CHECK (stage IN ('seed', 'traces', 'curated', 'prod')),
    tag           VARCHAR(32),
    row_count     INT NOT NULL DEFAULT 0,
    checksum      TEXT NOT NULL,
    published_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    published_by  UUID NOT NULL REFERENCES gratia.users(id),
    CONSTRAINT eval_dataset_versions_dataset_version_unique UNIQUE (dataset_id, version),
    CONSTRAINT eval_dataset_versions_version_positive CHECK (version >= 1),
    CONSTRAINT eval_dataset_versions_row_count_nonneg CHECK (row_count >= 0)
);

CREATE INDEX IF NOT EXISTS eval_dataset_versions_dataset_idx
    ON gratia.eval_dataset_versions (dataset_id, version DESC);

CREATE TABLE IF NOT EXISTS gratia.eval_dataset_rows (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    dataset_version_id  UUID NOT NULL REFERENCES gratia.eval_dataset_versions(id) ON DELETE CASCADE,
    position            INT NOT NULL,
    input               JSONB NOT NULL,
    expected            JSONB NOT NULL,
    metadata            JSONB NOT NULL DEFAULT '{}'::jsonb,
    CONSTRAINT eval_dataset_rows_position_unique UNIQUE (dataset_version_id, position),
    CONSTRAINT eval_dataset_rows_position_nonneg CHECK (position >= 0)
);

CREATE INDEX IF NOT EXISTS eval_dataset_rows_version_idx
    ON gratia.eval_dataset_rows (dataset_version_id, position ASC);

COMMENT ON TABLE gratia.eval_datasets IS
    'Logical eval dataset identity; versions are immutable once published.';
COMMENT ON TABLE gratia.eval_dataset_versions IS
    'Immutable published snapshot of eval cases (JSONL/CSV import).';
COMMENT ON TABLE gratia.eval_dataset_rows IS
    'Cases for a dataset version: input/expected/metadata JSONB.';

-- RBAC permissions (MVP: admin-only product surface; grant to system roles)
INSERT INTO gratia.permissions (code, description, assignable_to) VALUES
    ('eval.read', 'List and view eval datasets/versions/rows', 'user'),
    ('eval.manage', 'Create datasets and publish versions', 'user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('superadmin', 'admin', 'developer') AND p.code IN ('eval.read', 'eval.manage')
ON CONFLICT DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('analyst', 'readonly') AND p.code = 'eval.read'
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.role_permissions
WHERE permission_id IN (SELECT id FROM gratia.permissions WHERE code IN ('eval.read', 'eval.manage'));
DELETE FROM gratia.permissions WHERE code IN ('eval.read', 'eval.manage');
DROP TABLE IF EXISTS gratia.eval_dataset_rows;
DROP TABLE IF EXISTS gratia.eval_dataset_versions;
DROP TABLE IF EXISTS gratia.eval_datasets;
-- +goose StatementEnd
