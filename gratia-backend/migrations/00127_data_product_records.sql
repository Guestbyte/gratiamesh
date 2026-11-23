-- +goose Up
-- Data product records: attribute_schema, physical relations, knowledge↔DP links, RBAC.

-- +goose StatementBegin
CREATE SCHEMA IF NOT EXISTS gratia_records;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS attribute_schema JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS records_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS records_relation TEXT;
-- +goose StatementEnd

-- +goose StatementBegin
UPDATE gratia.data_products
SET records_enabled = true
WHERE kind IN ('entity', 'event', 'tabular', 'document')
  AND records_enabled = false;
-- +goose StatementEnd

-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS gratia.knowledge_data_products (
    knowledge_id UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    materialize_on_reindex BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (knowledge_id, data_product_id)
);
CREATE INDEX IF NOT EXISTS knowledge_data_products_dp_idx
    ON gratia.knowledge_data_products (data_product_id);
-- +goose StatementEnd

-- Backfill 1:1 from legacy knowledge_id on data_products.
-- +goose StatementBegin
INSERT INTO gratia.knowledge_data_products (knowledge_id, data_product_id, materialize_on_reindex)
SELECT knowledge_id, id, false
FROM gratia.data_products
WHERE knowledge_id IS NOT NULL
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose StatementBegin
INSERT INTO gratia.permissions (code, description, assignable_to) VALUES
    ('data_products.records_read', 'List and get data product records', 'user'),
    ('data_products.records_write', 'Create, update, soft-delete data product records and evolve schema', 'user')
ON CONFLICT (code) DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('superadmin', 'admin', 'developer')
  AND p.code IN ('data_products.records_read', 'data_products.records_write')
ON CONFLICT DO NOTHING;

INSERT INTO gratia.role_permissions (role_id, permission_id)
SELECT r.id, p.id FROM gratia.roles r, gratia.permissions p
WHERE r.name IN ('analyst', 'readonly')
  AND p.code = 'data_products.records_read'
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- Metrics view for Grafana / ops.
-- +goose StatementBegin
CREATE OR REPLACE VIEW gratia_metrics.data_product_records AS
SELECT
    COUNT(*) FILTER (WHERE records_enabled AND records_relation IS NOT NULL) AS dps_with_relation,
    COUNT(*) FILTER (WHERE records_enabled) AS dps_records_enabled,
    (SELECT COUNT(*) FROM gratia.knowledge_data_products) AS knowledge_dp_links,
    (SELECT COUNT(*) FROM gratia.knowledge_data_products WHERE materialize_on_reindex) AS materialize_links
FROM gratia.data_products;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP VIEW IF EXISTS gratia_metrics.data_product_records;
-- +goose StatementEnd

-- +goose StatementBegin
DELETE FROM gratia.role_permissions
WHERE permission_id IN (
    SELECT id FROM gratia.permissions
    WHERE code IN ('data_products.records_read', 'data_products.records_write')
);
DELETE FROM gratia.permissions
WHERE code IN ('data_products.records_read', 'data_products.records_write');
-- +goose StatementEnd

-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.knowledge_data_products;
-- +goose StatementEnd

-- +goose StatementBegin
ALTER TABLE gratia.data_products
    DROP COLUMN IF EXISTS records_relation,
    DROP COLUMN IF EXISTS records_enabled,
    DROP COLUMN IF EXISTS attribute_schema;
-- +goose StatementEnd

-- +goose StatementBegin
-- Leave gratia_records schema and any dp_* tables (ops may drop manually).
-- +goose StatementEnd
