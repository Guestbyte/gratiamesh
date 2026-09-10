-- +goose Up
-- +goose StatementBegin

-- Data contracts (PLAN_DATA_CONTRACTS.md Fase A/B).
-- Extends data_products with declarative quality rules and a validation
-- status consumed by the CertifyGate and the QualityCheckJob.

ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS quality_rules JSONB NOT NULL DEFAULT '[]'::jsonb;

COMMENT ON COLUMN gratia.data_products.quality_rules IS
    'Declarative data contract rules. Array of {id, type: freshness|completeness|validity, enabled, config, on_violation}. See PLAN_DATA_CONTRACTS.md §3.1.';

ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS last_checked_at TIMESTAMPTZ;

COMMENT ON COLUMN gratia.data_products.last_checked_at IS
    'Timestamp of the last QualityCheckJob evaluation for this data product.';

ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS validation_status TEXT NOT NULL DEFAULT 'unknown'
        CHECK (validation_status IN ('unknown', 'passed', 'failed', 'degraded'));

COMMENT ON COLUMN gratia.data_products.validation_status IS
    'Outcome of the last quality evaluation: unknown (never checked), passed, failed (contract violated), degraded (warn-only rule violated).';

-- Formal lineage (single source of truth; no redundant JSONB column on data_products).
CREATE TABLE IF NOT EXISTS gratia.data_lineage (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    source_type     TEXT NOT NULL CHECK (source_type IN ('knowledge', 'data_product', 'datasource', 'discovery_finding', 'external')),
    source_id       UUID,
    source_name     TEXT,
    transform       TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS data_lineage_dp_idx ON gratia.data_lineage (data_product_id);

-- Companion evidence table (Fase C, opt-in gate). Table exists from the
-- start so the schema is stable; enforcement lands with I6.
CREATE TABLE IF NOT EXISTS gratia.data_product_reconciliations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    data_product_id UUID NOT NULL REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    status          TEXT NOT NULL CHECK (status IN ('passed', 'failed')),
    checked_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    rows_compared   INTEGER,
    errors          JSONB NOT NULL DEFAULT '[]'::jsonb,
    notes           TEXT
);

CREATE INDEX IF NOT EXISTS data_product_reconciliations_dp_idx ON gratia.data_product_reconciliations (data_product_id);

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

DROP TABLE IF EXISTS gratia.data_product_reconciliations;
DROP TABLE IF EXISTS gratia.data_lineage;

ALTER TABLE gratia.data_products
    DROP COLUMN IF EXISTS validation_status;

ALTER TABLE gratia.data_products
    DROP COLUMN IF EXISTS last_checked_at;

ALTER TABLE gratia.data_products
    DROP COLUMN IF EXISTS quality_rules;

-- +goose StatementEnd