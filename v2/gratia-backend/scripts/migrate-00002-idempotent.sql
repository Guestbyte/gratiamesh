-- Idempotent apply of 00002_llms (for dev DBs that only ran 00001_init)
SET search_path TO gratia, public;

CREATE TABLE IF NOT EXISTS gratia.llms (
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

CREATE INDEX IF NOT EXISTS llms_provider_idx ON gratia.llms (provider);
CREATE INDEX IF NOT EXISTS llms_enabled_idx ON gratia.llms (enabled);

CREATE TABLE IF NOT EXISTS gratia.bifrost_sync_state (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    entity_type     TEXT NOT NULL CHECK (entity_type IN ('provider', 'key')),
    entity_id       UUID NOT NULL,
    bifrost_name    TEXT,
    last_synced_at  TIMESTAMPTZ,
    sync_status     TEXT NOT NULL DEFAULT 'pending' CHECK (sync_status IN ('pending', 'synced', 'failed')),
    error_message   TEXT,
    UNIQUE(entity_type, entity_id)
);

ALTER TABLE gratia.agents ADD COLUMN IF NOT EXISTS llm_id UUID REFERENCES gratia.llms(id) ON DELETE SET NULL;
