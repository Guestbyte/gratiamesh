-- +goose Up
-- +goose StatementBegin
-- Agent exposure channels (API pack metadata optional; web_embed for iframe guests).
-- See docs/PLAN_AGENT_CHANNELS.md.

CREATE TABLE IF NOT EXISTS gratia.agent_channels (
    id               UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    agent_id         UUID NOT NULL REFERENCES gratia.agents(id) ON DELETE CASCADE,
    kind             TEXT NOT NULL
                     CHECK (kind IN ('api', 'web_embed')),
    name             TEXT NOT NULL DEFAULT '',
    enabled          BOOLEAN NOT NULL DEFAULT true,
    -- api: SHA-256 hex of ch_* plaintext (show-once). web_embed: unused (guest JWT minted by id).
    key_hash         TEXT,
    key_prefix       TEXT NOT NULL DEFAULT '',
    allowed_origins  TEXT[] NOT NULL DEFAULT '{}',
    welcome_message  TEXT NOT NULL DEFAULT '',
    created_by       UUID REFERENCES gratia.users(id),
    last_used_at     TIMESTAMPTZ,
    created_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at       TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT agent_channels_name_len CHECK (char_length(name) BETWEEN 0 AND 128)
);

CREATE INDEX IF NOT EXISTS agent_channels_agent_kind_idx
    ON gratia.agent_channels (agent_id, kind);

CREATE UNIQUE INDEX IF NOT EXISTS agent_channels_api_key_hash_uidx
    ON gratia.agent_channels (key_hash)
    WHERE kind = 'api' AND key_hash IS NOT NULL;

COMMENT ON TABLE gratia.agent_channels IS
  'Admin-managed exposure channels per agent (API keys ch_* and web embed guests).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.agent_channels_api_key_hash_uidx;
DROP INDEX IF EXISTS gratia.agent_channels_agent_kind_idx;
DROP TABLE IF EXISTS gratia.agent_channels;
-- +goose StatementEnd
