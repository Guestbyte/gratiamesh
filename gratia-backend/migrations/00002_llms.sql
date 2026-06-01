-- +goose Up
-- +goose StatementBegin

-- Tabla LLMs — fuente de verdad para modelos de lenguaje
CREATE TABLE gratia.llms (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL UNIQUE,
    provider        TEXT NOT NULL,
    model_name      TEXT NOT NULL,
    base_url        TEXT,
    api_key         TEXT,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    max_input_tokens INT,
    max_output_tokens INT,
    temperature     FLOAT DEFAULT 1.0,
    extra           JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.llms (provider);
CREATE INDEX ON gratia.llms (enabled);

-- Tabla de estado de sincronización con Bifrost
CREATE TABLE gratia.bifrost_sync_state (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type     TEXT NOT NULL CHECK (entity_type IN ('provider', 'key')),
    entity_id       UUID NOT NULL,
    bifrost_name    TEXT,
    last_synced_at  TIMESTAMPTZ,
    sync_status     TEXT NOT NULL DEFAULT 'pending' CHECK (sync_status IN ('pending', 'synced', 'failed')),
    error_message   TEXT,
    UNIQUE(entity_type, entity_id)
);

-- Añadir llm_id a agents para la relación
ALTER TABLE gratia.agents ADD COLUMN llm_id UUID REFERENCES gratia.llms(id) ON DELETE SET NULL;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.agents DROP COLUMN IF EXISTS llm_id;
DROP TABLE IF EXISTS gratia.bifrost_sync_state;
DROP TABLE IF EXISTS gratia.llms;

-- +goose StatementEnd
