-- +goose Up
-- +goose StatementBegin

-- Enable required extensions
CREATE EXTENSION IF NOT EXISTS "pgcrypto";
CREATE EXTENSION IF NOT EXISTS "pg_trgm";
CREATE EXTENSION IF NOT EXISTS "pg_stat_statements";

-- Enable pgvector extension (may already be enabled by postgres init)
CREATE EXTENSION IF NOT EXISTS "vector";

-- Create schemas
CREATE SCHEMA IF NOT EXISTS gratia;

-- Users table with Argon2id password hashing (PHC format)
CREATE TABLE gratia.users (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    email           TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    password_hash   TEXT NOT NULL,  -- PHC: $argon2id$v=19$m=65536,t=1,p=4$<salt>$<hash>
    role            TEXT NOT NULL DEFAULT 'user' CHECK (role IN ('admin', 'user')),
    enabled         BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.users (email);

-- API keys per user (for programmatic access)
CREATE TABLE gratia.api_keys (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    key_hash    TEXT NOT NULL,  -- hash of the actual key (not the key itself)
    name        TEXT,
    enabled     BOOLEAN NOT NULL DEFAULT true,
    last_used_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at  TIMESTAMPTZ
);

CREATE INDEX ON gratia.api_keys (user_id);

-- App settings (single row, singleton pattern)
CREATE TABLE gratia.app_settings (
    id                          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    current_embedding_model     TEXT DEFAULT 'openai/text-embedding-3-small/1536',
    pending_embedding_model     TEXT,
    log_level                   TEXT NOT NULL DEFAULT 'INFO' CHECK (log_level IN ('DEBUG', 'INFO', 'WARN', 'ERROR')),
    max_concurrent_upstream     INT NOT NULL DEFAULT 200,
    default_chunk_size          INT NOT NULL DEFAULT 800,
    default_chunk_overlap       INT NOT NULL DEFAULT 100,
    hnsw_m                      INT NOT NULL DEFAULT 16,
    hnsw_ef_construction        INT NOT NULL DEFAULT 64,
    hnsw_ef_search              INT NOT NULL DEFAULT 40,
    rate_limit_enabled          BOOLEAN NOT NULL DEFAULT true,
    rate_limit_per_minute       INT NOT NULL DEFAULT 250,
    branding_name               TEXT DEFAULT 'GratiaMesh',
    branding_logo_url           TEXT,
    branding_avatar_mime        TEXT,
    branding_avatar_data        BYTEA,
    llm_provider_defaults       JSONB NOT NULL DEFAULT '{}',
    updated_at                  TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Seed default settings
INSERT INTO gratia.app_settings DEFAULT VALUES;

-- LLM providers (intent declarativo — reconciled to Bifrost)
CREATE TABLE gratia.llm_providers (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL UNIQUE,
    kind            TEXT NOT NULL CHECK (kind IN ('openai', 'anthropic', 'google', 'azure', 'groq', 'ollama', 'custom')),
    config          JSONB NOT NULL DEFAULT '{}',
    enabled         BOOLEAN NOT NULL DEFAULT true,
    last_synced_at  TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Agents table
CREATE TABLE gratia.agents (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    indicator       TEXT NOT NULL UNIQUE,
    name            TEXT NOT NULL,
    agent_type      TEXT NOT NULL DEFAULT 'simple_chat' CHECK (agent_type IN ('simple_chat', 'rag', 'external')),
    llm_provider_id UUID REFERENCES gratia.llm_providers(id) ON DELETE SET NULL,
    system_prompt   TEXT,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    avatar_url      TEXT,
    knowledge_ids   UUID[] DEFAULT '{}',
    chat_memory_limit INT NOT NULL DEFAULT 20,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.agents (indicator);
CREATE INDEX ON gratia.agents (enabled);

-- Agent runs (for tracking async execution)
CREATE TABLE gratia.agent_runs (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id    UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    user_id     UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    status      TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'running', 'completed', 'failed', 'cancelled')),
    input       JSONB,
    output      JSONB,
    tokens_in   INT,
    tokens_out  INT,
    error       TEXT,
    started_at  TIMESTAMPTZ,
    completed_at TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.agent_runs (agent_id, created_at DESC);
CREATE INDEX ON gratia.agent_runs (user_id, created_at DESC);
CREATE INDEX ON gratia.agent_runs (status);

-- Agent run chunks (for SSE streaming bridge)
CREATE TABLE gratia.agent_run_chunks (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id      UUID NOT NULL REFERENCES gratia.agent_runs(id) ON DELETE CASCADE,
    ord         INT NOT NULL,
    content     TEXT NOT NULL,
    metadata    JSONB NOT NULL DEFAULT '{}',
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (run_id, ord)
);

CREATE INDEX ON gratia.agent_run_chunks (run_id, ord);

-- Chat sessions (D16 — persistent chat memory)
CREATE TABLE gratia.chat_sessions (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    agent_id        UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    title           TEXT,
    message_count   INT NOT NULL DEFAULT 0,
    metadata        JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    last_active_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.chat_sessions (user_id, last_active_at DESC);
CREATE INDEX ON gratia.chat_sessions (agent_id);

-- Chat messages (D16 — ordered messages with token tracking)
CREATE TABLE gratia.chat_messages (
    id           UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    session_id   UUID NOT NULL REFERENCES gratia.chat_sessions(id) ON DELETE CASCADE,
    ord          INT NOT NULL,
    role         TEXT NOT NULL CHECK (role IN ('system', 'user', 'assistant', 'tool')),
    content      TEXT NOT NULL,
    tool_calls   JSONB,
    tool_call_id TEXT,
    tokens_in    INT,
    tokens_out   INT,
    metadata     JSONB NOT NULL DEFAULT '{}',
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (session_id, ord)
);

CREATE INDEX ON gratia.chat_messages (session_id, ord);

-- Knowledge documents
CREATE TABLE gratia.knowledge (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL,
    description     TEXT,
    content_type    TEXT,  -- mime type
    file_name       TEXT,
    file_size       BIGINT,
    extracted_text  TEXT,  -- persisted to avoid re-Tika on reingest
    status          TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'extracting', 'embedding', 'ready', 'error')),
    metadata        JSONB NOT NULL DEFAULT '{}',
    error_count     INT NOT NULL DEFAULT 0,
    last_error      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.knowledge (status);
CREATE INDEX ON gratia.knowledge USING gin (name gin_trgm_ops);

-- Knowledge chunks (text only — no embeddings, partitioned by knowledge_id)
CREATE TABLE gratia.knowledge_chunks (
    id            UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    knowledge_id  UUID NOT NULL REFERENCES gratia.knowledge(id) ON DELETE CASCADE,
    ord           INT NOT NULL,
    content       TEXT NOT NULL,
    char_count    INT NOT NULL,
    created_at    TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (knowledge_id, ord)
);

-- GIN trigram index for lexical search (does not depend on embedding model)
CREATE INDEX ON gratia.knowledge_chunks USING gin (content gin_trgm_ops);

-- Chunk embeddings (D15 — separate table, partitioned by embedding_model)
CREATE TABLE gratia.chunk_embeddings (
    chunk_id         UUID NOT NULL REFERENCES gratia.knowledge_chunks(id) ON DELETE CASCADE,
    embedding_model  TEXT NOT NULL,
    embedding_dim    INT NOT NULL,
    embedding        vector,  -- dimension varies; cast in partial indexes per partition
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (chunk_id, embedding_model)
);

-- Datasources (SQL probe + CRUD)
CREATE TABLE gratia.datasources (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name            TEXT NOT NULL,
    kind            TEXT NOT NULL CHECK (kind IN ('postgres', 'mysql', 'sqlserver', 'oracle')),
    config          JSONB NOT NULL DEFAULT '{}',  -- encrypted credentials
    status          TEXT NOT NULL DEFAULT 'unknown' CHECK (status IN ('unknown', 'connected', 'error')),
    last_probed_at  TIMESTAMPTZ,
    last_probe_error TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.datasources (kind);

-- Failed jobs / DLQ (D14 — River OSS does not have built-in DLQ)
CREATE TABLE gratia.failed_jobs (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    job_kind        TEXT NOT NULL,
    job_args        JSONB NOT NULL,
    attempts        INT NOT NULL,
    last_error      TEXT NOT NULL,
    error_kind      TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    original_id     BIGINT,
    retried_at      TIMESTAMPTZ,
    retried_by      UUID REFERENCES gratia.users(id) ON DELETE SET NULL
);

CREATE INDEX ON gratia.failed_jobs (job_kind, created_at DESC);

-- Feedback (thumb up/down)
CREATE TABLE gratia.feedback (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    knowledge_id    UUID REFERENCES gratia.knowledge(id) ON DELETE SET NULL,
    message_id      UUID REFERENCES gratia.chat_messages(id) ON DELETE SET NULL,
    run_id          UUID REFERENCES gratia.agent_runs(id) ON DELETE SET NULL,
    rating          INT NOT NULL CHECK (rating IN (-1, 1)),  -- -1 = down, 1 = up
    comment         TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Usage log (for tracking LLM usage)
CREATE TABLE gratia.usage_log (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id         UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    provider_id     UUID REFERENCES gratia.llm_providers(id) ON DELETE SET NULL,
    model           TEXT NOT NULL,
    operation       TEXT NOT NULL CHECK (operation IN ('chat', 'embed', 'image', 'speech', 'transcription')),
    tokens_in       INT NOT NULL DEFAULT 0,
    tokens_out      INT NOT NULL DEFAULT 0,
    latency_ms      INT,
    cost_estimate   NUMERIC(20, 10),
    metadata        JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX ON gratia.usage_log (user_id, created_at DESC);
CREATE INDEX ON gratia.usage_log (provider_id, created_at DESC);

-- Seed admin user (password: root, hashed with default Argon2id params)
-- Login: POST /api/v1/auth/login { "email": "root", "password": "root" }
INSERT INTO gratia.users (email, name, password_hash, role)
VALUES ('root', 'Root', '$argon2id$v=19$m=65536,t=1,p=4$/S3ot5KsLsMFzjPw+rlKvg$pZ+X2fwNrLJbskUvHWh9OUT4GWWgI3KV9aKkFgTEJkI', 'admin');

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.usage_log CASCADE;
DROP TABLE IF EXISTS gratia.feedback CASCADE;
DROP TABLE IF EXISTS gratia.failed_jobs CASCADE;
DROP TABLE IF EXISTS gratia.datasources CASCADE;
DROP TABLE IF EXISTS gratia.chunk_embeddings CASCADE;
DROP TABLE IF EXISTS gratia.knowledge_chunks CASCADE;
DROP TABLE IF EXISTS gratia.knowledge CASCADE;
DROP TABLE IF EXISTS gratia.chat_messages CASCADE;
DROP TABLE IF EXISTS gratia.chat_sessions CASCADE;
DROP TABLE IF EXISTS gratia.agent_run_chunks CASCADE;
DROP TABLE IF EXISTS gratia.agent_runs CASCADE;
DROP TABLE IF EXISTS gratia.agents CASCADE;
DROP TABLE IF EXISTS gratia.llm_providers CASCADE;
DROP TABLE IF EXISTS gratia.app_settings CASCADE;
DROP TABLE IF EXISTS gratia.api_keys CASCADE;
DROP TABLE IF EXISTS gratia.users CASCADE;
DROP SCHEMA IF EXISTS gratia CASCADE;
-- +goose StatementEnd
