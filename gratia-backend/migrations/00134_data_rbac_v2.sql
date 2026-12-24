-- +goose Up
-- +goose StatementBegin

CREATE TABLE IF NOT EXISTS gratia.data_product_row_rules (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    subject_type    TEXT NOT NULL CHECK (subject_type IN ('any', 'user', 'group')),
    subject_id      UUID,
    column_name     TEXT NOT NULL,
    operator        TEXT NOT NULL CHECK (operator IN ('eq', 'neq', 'in')),
    value           TEXT,
    value_ref       TEXT CHECK (value_ref IN ('$user.email', '$user.id', '$user.groups')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT data_product_row_rules_subject_check CHECK ((subject_type = 'any') = (subject_id IS NULL)),
    CONSTRAINT data_product_row_rules_value_check CHECK ((value IS NULL) <> (value_ref IS NULL))
);

CREATE INDEX IF NOT EXISTS data_product_row_rules_dp_idx
    ON gratia.data_product_row_rules (data_product_id);

ALTER TABLE gratia.pii_registry
    ADD COLUMN IF NOT EXISTS unmask_groups UUID[] NOT NULL DEFAULT '{}';

ALTER TABLE gratia.knowledge_documents
    ADD COLUMN IF NOT EXISTS allowed_groups UUID[] NOT NULL DEFAULT '{}';

CREATE INDEX IF NOT EXISTS knowledge_documents_allowed_groups_gin
    ON gratia.knowledge_documents USING GIN (allowed_groups);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.knowledge_documents_allowed_groups_gin;
ALTER TABLE gratia.knowledge_documents DROP COLUMN IF EXISTS allowed_groups;
ALTER TABLE gratia.pii_registry DROP COLUMN IF EXISTS unmask_groups;
DROP INDEX IF EXISTS gratia.data_product_row_rules_dp_idx;
DROP TABLE IF EXISTS gratia.data_product_row_rules;
-- +goose StatementEnd
