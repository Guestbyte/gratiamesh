-- +goose Up
-- +goose StatementBegin

-- Gold catalog (single-tenant MVP; no gratia.tenants).
-- Discovery Validate promotes findings into these tables and sets promoted_to.

CREATE TABLE IF NOT EXISTS gratia.data_products (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL,
    display_name    TEXT NOT NULL,
    description     TEXT,
    version         TEXT NOT NULL DEFAULT '1.0.0',
    status          TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'suggested', 'in_review', 'production', 'published', 'deprecated', 'archived')),
    kind            TEXT NOT NULL DEFAULT 'entity'
        CHECK (kind IN ('entity', 'event', 'metric', 'relationship', 'rule', 'tabular', 'document')),
    owner_function  TEXT,
    owner_user_id   UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    formula         TEXT,
    grain           TEXT,
    anchors         JSONB NOT NULL DEFAULT '[]'::jsonb,
    source_type     TEXT NOT NULL DEFAULT 'entity_query'
        CHECK (source_type IN (
            'parquet', 'csv', 'json', 'sql_query', 'entity_query', 'derived', 'knowledge'
        )),
    source_config   JSONB NOT NULL DEFAULT '{}'::jsonb,
    knowledge_id    UUID REFERENCES gratia.knowledge(id) ON DELETE SET NULL,
    pii_handling    TEXT CHECK (pii_handling IS NULL OR pii_handling IN ('allow', 'mask', 'redact', 'block')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (name, version)
);

CREATE INDEX IF NOT EXISTS data_products_status_idx ON gratia.data_products (status);
CREATE INDEX IF NOT EXISTS data_products_knowledge_idx ON gratia.data_products (knowledge_id);

CREATE TABLE IF NOT EXISTS gratia.glossary (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    term            TEXT NOT NULL,
    definition      TEXT NOT NULL DEFAULT '',
    synonyms        TEXT[] NOT NULL DEFAULT '{}',
    context         TEXT,
    knowledge_id    UUID REFERENCES gratia.knowledge(id) ON DELETE SET NULL,
    data_product_id UUID REFERENCES gratia.data_products(id) ON DELETE SET NULL,
    owner_function  TEXT,
    status          TEXT NOT NULL DEFAULT 'draft'
        CHECK (status IN ('draft', 'in_review', 'production', 'deprecated')),
    approved_by     UUID REFERENCES gratia.users(id) ON DELETE SET NULL,
    approved_at     TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (term)
);

CREATE INDEX IF NOT EXISTS glossary_status_idx ON gratia.glossary (status);
CREATE INDEX IF NOT EXISTS glossary_knowledge_idx ON gratia.glossary (knowledge_id);

CREATE TABLE IF NOT EXISTS gratia.pii_registry (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id    UUID REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    data_product_id UUID REFERENCES gratia.data_products(id) ON DELETE CASCADE,
    column_name     TEXT NOT NULL DEFAULT '',
    pii_type        TEXT NOT NULL,
    detected_by     TEXT NOT NULL DEFAULT 'manual',
    confidence      REAL NOT NULL DEFAULT 1.0,
    handling        TEXT NOT NULL DEFAULT 'mask'
        CHECK (handling IN ('allow', 'mask', 'redact', 'block')),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT pii_registry_scope_check CHECK (
        (knowledge_id IS NOT NULL AND data_product_id IS NULL)
        OR (knowledge_id IS NULL AND data_product_id IS NOT NULL)
        OR (knowledge_id IS NOT NULL AND data_product_id IS NOT NULL)
    )
);

CREATE INDEX IF NOT EXISTS pii_registry_knowledge_idx ON gratia.pii_registry (knowledge_id);
CREATE INDEX IF NOT EXISTS pii_registry_dp_idx ON gratia.pii_registry (data_product_id);

-- Agent bind to certified catalog (I4+ minimal).
ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS data_product_ids UUID[] NOT NULL DEFAULT '{}';

ALTER TABLE gratia.agents
    ADD COLUMN IF NOT EXISTS glossary_ids UUID[] NOT NULL DEFAULT '{}';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.agents DROP COLUMN IF EXISTS glossary_ids;
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS data_product_ids;

DROP INDEX IF EXISTS gratia.pii_registry_dp_idx;
DROP INDEX IF EXISTS gratia.pii_registry_knowledge_idx;
DROP TABLE IF EXISTS gratia.pii_registry;

DROP INDEX IF EXISTS gratia.glossary_knowledge_idx;
DROP INDEX IF EXISTS gratia.glossary_status_idx;
DROP TABLE IF EXISTS gratia.glossary;

DROP INDEX IF EXISTS gratia.data_products_knowledge_idx;
DROP INDEX IF EXISTS gratia.data_products_status_idx;
DROP TABLE IF EXISTS gratia.data_products;

-- +goose StatementEnd
