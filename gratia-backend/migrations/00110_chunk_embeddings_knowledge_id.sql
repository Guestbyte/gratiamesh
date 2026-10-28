-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.chunk_embeddings
    ADD COLUMN IF NOT EXISTS knowledge_id UUID;

UPDATE gratia.chunk_embeddings ce
SET knowledge_id = kc.knowledge_id
FROM gratia.knowledge_chunks kc
WHERE kc.id = ce.chunk_id
  AND ce.knowledge_id IS NULL;

DELETE FROM gratia.chunk_embeddings WHERE knowledge_id IS NULL;

ALTER TABLE gratia.chunk_embeddings
    ALTER COLUMN knowledge_id SET NOT NULL;

ALTER TABLE gratia.chunk_embeddings
    DROP CONSTRAINT IF EXISTS chunk_embeddings_knowledge_id_fkey;
ALTER TABLE gratia.chunk_embeddings
    ADD CONSTRAINT chunk_embeddings_knowledge_id_fkey
    FOREIGN KEY (knowledge_id) REFERENCES gratia.knowledge(id) ON DELETE CASCADE;

CREATE INDEX IF NOT EXISTS chunk_embeddings_knowledge_model_idx
    ON gratia.chunk_embeddings (knowledge_id, embedding_model);

CREATE OR REPLACE FUNCTION gratia.chunk_embeddings_set_knowledge()
RETURNS trigger
LANGUAGE plpgsql
AS $$
BEGIN
    IF NEW.knowledge_id IS NULL THEN
        SELECT kc.knowledge_id INTO NEW.knowledge_id
        FROM gratia.knowledge_chunks kc
        WHERE kc.id = NEW.chunk_id;
    END IF;
    IF NEW.knowledge_id IS NULL THEN
        RAISE EXCEPTION 'chunk_embeddings: chunk % has no knowledge', NEW.chunk_id;
    END IF;
    RETURN NEW;
END;
$$;

DROP TRIGGER IF EXISTS chunk_embeddings_set_knowledge ON gratia.chunk_embeddings;
CREATE TRIGGER chunk_embeddings_set_knowledge
    BEFORE INSERT OR UPDATE OF chunk_id, knowledge_id
    ON gratia.chunk_embeddings
    FOR EACH ROW
    EXECUTE FUNCTION gratia.chunk_embeddings_set_knowledge();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS chunk_embeddings_set_knowledge ON gratia.chunk_embeddings;
DROP FUNCTION IF EXISTS gratia.chunk_embeddings_set_knowledge();
DROP INDEX IF EXISTS gratia.chunk_embeddings_knowledge_model_idx;
ALTER TABLE gratia.chunk_embeddings DROP CONSTRAINT IF EXISTS chunk_embeddings_knowledge_id_fkey;
ALTER TABLE gratia.chunk_embeddings DROP COLUMN IF EXISTS knowledge_id;
-- +goose StatementEnd
