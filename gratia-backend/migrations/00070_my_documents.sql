-- +goose Up
-- +goose StatementBegin
-- "Mis Documentos": RAG personal del usuario end-user (Q1.4 / G13).
-- owner_user_id NULL  = colección global/admin (comportamiento actual).
-- owner_user_id NOT NULL = colección personal del usuario; solo su owner la
-- puede listar/descargar/borrar y el retriever solo la incluye si el trigger
-- user es el owner.
ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS owner_user_id UUID REFERENCES gratia.users(id) ON DELETE SET NULL;

CREATE INDEX IF NOT EXISTS idx_knowledge_owner_user_id
    ON gratia.knowledge (owner_user_id) WHERE owner_user_id IS NOT NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_knowledge_owner_user_id;
ALTER TABLE gratia.knowledge
    DROP COLUMN IF EXISTS owner_user_id;
-- +goose StatementEnd