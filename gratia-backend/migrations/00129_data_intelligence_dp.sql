-- +goose Up
-- +goose StatementBegin
-- Data Intelligence (DI) flags + source-agnostic DP candidates.
-- See docs/PLAN_DATA_INTELLIGENCE_DP.md (§9 soft migrate, §12 security).

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS di_enabled BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS di_auto_create_dp BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS di_schema_drift_on_sync BOOLEAN NOT NULL DEFAULT false,
    ADD COLUMN IF NOT EXISTS di_llm_id UUID NULL REFERENCES gratia.llms(id) ON DELETE SET NULL,
    ADD COLUMN IF NOT EXISTS di_llm_probed BOOLEAN NOT NULL DEFAULT false;

-- Soft migrate: any legacy profile ≠ off turns DI on, but di_llm_probed stays
-- false so graph/DP LLM jobs are paused until an admin probes the DI LLM.
UPDATE gratia.knowledge
SET di_enabled = (discovery_profile <> 'off');

COMMENT ON COLUMN gratia.knowledge.di_enabled IS
    'Data Intelligence on/off. discovery_profile is kept in sync (off|deep) for compat.';
COMMENT ON COLUMN gratia.knowledge.di_llm_probed IS
    'True once di_llm_id (or the app default) passed a probe; DI LLM jobs are paused while false.';

ALTER TABLE gratia.data_products
    ADD COLUMN IF NOT EXISTS product_key TEXT,
    ADD COLUMN IF NOT EXISTS pending_fields JSONB NOT NULL DEFAULT '[]'::jsonb;

CREATE UNIQUE INDEX IF NOT EXISTS data_products_knowledge_product_key_uidx
    ON gratia.data_products (knowledge_id, product_key)
    WHERE product_key IS NOT NULL;

ALTER TABLE gratia.data_products DROP CONSTRAINT IF EXISTS data_products_status_check;
ALTER TABLE gratia.data_products
    ADD CONSTRAINT data_products_status_check
    CHECK (status IN ('draft', 'suggested', 'in_review', 'production', 'published', 'deprecated', 'archived', 'rejected'));

-- Runs recorded while DI is on but the DI LLM is not probed yet.
ALTER TABLE gratia.discovery_runs DROP CONSTRAINT IF EXISTS discovery_runs_profile_check;
ALTER TABLE gratia.discovery_runs
    ADD CONSTRAINT discovery_runs_profile_check
    CHECK (profile IN ('lite', 'standard', 'deep', 'paused'));

CREATE TABLE IF NOT EXISTS gratia.knowledge_di_rejected_keys (
    knowledge_id UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    product_key  TEXT NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (knowledge_id, product_key)
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.knowledge_di_rejected_keys;

ALTER TABLE gratia.discovery_runs DROP CONSTRAINT IF EXISTS discovery_runs_profile_check;
DELETE FROM gratia.discovery_runs WHERE profile = 'paused';
ALTER TABLE gratia.discovery_runs
    ADD CONSTRAINT discovery_runs_profile_check
    CHECK (profile IN ('lite', 'standard', 'deep'));

ALTER TABLE gratia.data_products DROP CONSTRAINT IF EXISTS data_products_status_check;
UPDATE gratia.data_products SET status = 'archived' WHERE status = 'rejected';
ALTER TABLE gratia.data_products
    ADD CONSTRAINT data_products_status_check
    CHECK (status IN ('draft', 'suggested', 'in_review', 'production', 'published', 'deprecated', 'archived'));

DROP INDEX IF EXISTS gratia.data_products_knowledge_product_key_uidx;
ALTER TABLE gratia.data_products
    DROP COLUMN IF EXISTS pending_fields,
    DROP COLUMN IF EXISTS product_key;

ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS di_llm_probed,
    DROP COLUMN IF EXISTS di_llm_id,
    DROP COLUMN IF EXISTS di_schema_drift_on_sync,
    DROP COLUMN IF EXISTS di_auto_create_dp,
    DROP COLUMN IF EXISTS di_enabled;
-- +goose StatementEnd
