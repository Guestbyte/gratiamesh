-- +goose Up
-- +goose StatementBegin
-- Mis Documentos: marks user-owned personal collections. owner_user_id alone is
-- also set on shared collections (collection owner), so it cannot identify them.
-- A separate table keeps gratia.knowledge unchanged (sqlc scans SELECT *).
CREATE TABLE IF NOT EXISTS gratia.knowledge_personal (
    knowledge_id UUID PRIMARY KEY REFERENCES gratia.knowledge(id) ON DELETE CASCADE
);

-- Backfill: personal uploads store their file under userdocs/.
INSERT INTO gratia.knowledge_personal (knowledge_id)
SELECT DISTINCT k.id
FROM gratia.knowledge k
JOIN gratia.knowledge_documents d ON d.knowledge_id = k.id
WHERE k.owner_user_id IS NOT NULL
  AND d.storage_key LIKE 'userdocs/%'
ON CONFLICT DO NOTHING;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS gratia.knowledge_personal;
-- +goose StatementEnd
