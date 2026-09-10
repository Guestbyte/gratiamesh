-- +goose Up
-- +goose StatementBegin
-- OpenAI Responses API — server-side conversations (W3).
-- See docs/PLAN_RESPONSES_API.md.

CREATE TABLE IF NOT EXISTS gratia.conversations (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    public_id       TEXT NOT NULL UNIQUE,
    user_id         UUID NOT NULL REFERENCES gratia.users(id) ON DELETE CASCADE,
    agent_id        UUID NULL REFERENCES gratia.agents(id) ON DELETE SET NULL,
    metadata        JSONB NOT NULL DEFAULT '{}',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS gratia.conversation_items (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    conversation_id UUID NOT NULL REFERENCES gratia.conversations(id) ON DELETE CASCADE,
    item_json       JSONB NOT NULL,
    response_id     UUID NULL REFERENCES gratia.response_records(id) ON DELETE SET NULL,
    seq             INT NOT NULL,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    UNIQUE (conversation_id, seq)
);

ALTER TABLE gratia.response_records
    ADD CONSTRAINT response_records_conversation_id_fkey
    FOREIGN KEY (conversation_id) REFERENCES gratia.conversations(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS conversations_user_id_idx
    ON gratia.conversations (user_id, created_at DESC);

CREATE INDEX IF NOT EXISTS conversation_items_conversation_id_seq_idx
    ON gratia.conversation_items (conversation_id, seq);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.response_records DROP CONSTRAINT IF EXISTS response_records_conversation_id_fkey;
DROP TABLE IF EXISTS gratia.conversation_items;
DROP TABLE IF EXISTS gratia.conversations;
-- +goose StatementEnd
