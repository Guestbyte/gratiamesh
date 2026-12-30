-- +goose Up
-- +goose StatementBegin
-- Deleting a document removes its chunks (and their embeddings, ON DELETE CASCADE)
-- in the same statement, so deleted content is never retrievable before the reindex.
ALTER TABLE gratia.knowledge_chunks DROP CONSTRAINT IF EXISTS knowledge_chunks_document_id_fkey;
ALTER TABLE gratia.knowledge_chunks
    ADD CONSTRAINT knowledge_chunks_document_id_fkey
    FOREIGN KEY (document_id) REFERENCES gratia.knowledge_documents(id) ON DELETE CASCADE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.knowledge_chunks DROP CONSTRAINT IF EXISTS knowledge_chunks_document_id_fkey;
ALTER TABLE gratia.knowledge_chunks
    ADD CONSTRAINT knowledge_chunks_document_id_fkey
    FOREIGN KEY (document_id) REFERENCES gratia.knowledge_documents(id) ON DELETE SET NULL;
-- +goose StatementEnd
