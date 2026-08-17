-- +goose Up
-- +goose StatementBegin
-- OpenAI Responses API — persisted response records (W2+).
-- See docs/PLAN_RESPONSES_API.md.

CREATE TABLE IF NOT EXISTS gratia.response_records (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    public_id       TEXT NOT NULL UNIQUE,
    user_id         UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    agent_id        UUID NULL REFERENCES gratia.agents(id) ON DELETE SET NULL,
    llm_id          UUID NULL REFERENCES gratia.llms(id) ON DELETE SET NULL,
    conversation_id UUID NULL,
    model_public    TEXT NOT NULL,
    status          TEXT NOT NULL DEFAULT 'completed',
    input_json      JSONB NOT NULL DEFAULT '{}',
    output_json     JSONB NOT NULL DEFAULT '[]',
    usage_json      JSONB NOT NULL DEFAULT '{}',
    messages_after  JSONB NOT NULL DEFAULT '[]',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    expires_at      TIMESTAMPTZ NOT NULL DEFAULT (now() + interval '30 days')
);

CREATE INDEX IF NOT EXISTS response_records_user_id_created_at_idx
    ON gratia.response_records (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS response_records_public_id_idx
    ON gratia.response_records (public_id);

CREATE INDEX IF NOT EXISTS response_records_conversation_id_idx
    ON gratia.response_records (conversation_id)
    WHERE conversation_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.response_records;
-- +goose StatementEnd
