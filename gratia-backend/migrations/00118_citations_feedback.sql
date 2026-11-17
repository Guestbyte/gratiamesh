-- +goose Up
-- +goose StatementBegin
-- Slice C: link chunks to source documents for verifiable citations.
ALTER TABLE gratia.knowledge_chunks
    ADD COLUMN IF NOT EXISTS document_id UUID REFERENCES gratia.knowledge_documents(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS knowledge_chunks_document_id_idx
    ON gratia.knowledge_chunks (document_id)
    WHERE document_id IS NOT NULL;

-- Slice A: one thumb per user per message (upsert target).
CREATE UNIQUE INDEX IF NOT EXISTS feedback_user_message_uidx
    ON gratia.feedback (user_id, message_id)
    WHERE message_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS feedback_message_id_idx
    ON gratia.feedback (message_id)
    WHERE message_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.feedback_message_id_idx;
DROP INDEX IF EXISTS gratia.feedback_user_message_uidx;
DROP INDEX IF EXISTS gratia.knowledge_chunks_document_id_idx;
ALTER TABLE gratia.knowledge_chunks DROP COLUMN IF EXISTS document_id;
-- +goose StatementEnd
