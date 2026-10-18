-- +goose Up
-- +goose StatementBegin
-- Stable logical IDs for config import/export (CONFIG_IMPORT_EXPORT_PLAN §7 / Épica H).

ALTER TABLE gratia.knowledge
    ADD COLUMN IF NOT EXISTS slug TEXT;

ALTER TABLE gratia.datasources
    ADD COLUMN IF NOT EXISTS slug TEXT;

-- Backfill from name (lowercase kebab). Empty → 'item'.
UPDATE gratia.knowledge
SET slug = NULLIF(
    trim(both '-' FROM lower(regexp_replace(coalesce(name, ''), '[^a-zA-Z0-9]+', '-', 'g'))),
    ''
)
WHERE slug IS NULL OR slug = '';

UPDATE gratia.knowledge
SET slug = 'knowledge'
WHERE slug IS NULL OR slug = '';

UPDATE gratia.datasources
SET slug = NULLIF(
    trim(both '-' FROM lower(regexp_replace(coalesce(name, ''), '[^a-zA-Z0-9]+', '-', 'g'))),
    ''
)
WHERE slug IS NULL OR slug = '';

UPDATE gratia.datasources
SET slug = 'datasource'
WHERE slug IS NULL OR slug = '';

-- Disambiguate collisions within each table (name-2, name-3, …).
WITH ranked AS (
    SELECT id, slug,
           row_number() OVER (PARTITION BY slug ORDER BY created_at, id) AS rn
    FROM gratia.knowledge
)
UPDATE gratia.knowledge k
SET slug = ranked.slug || '-' || ranked.rn::text
FROM ranked
WHERE k.id = ranked.id AND ranked.rn > 1;

WITH ranked AS (
    SELECT id, slug,
           row_number() OVER (PARTITION BY slug ORDER BY created_at, id) AS rn
    FROM gratia.datasources
)
UPDATE gratia.datasources d
SET slug = ranked.slug || '-' || ranked.rn::text
FROM ranked
WHERE d.id = ranked.id AND ranked.rn > 1;

ALTER TABLE gratia.knowledge
    ALTER COLUMN slug SET NOT NULL;

ALTER TABLE gratia.datasources
    ALTER COLUMN slug SET NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS knowledge_slug_uidx ON gratia.knowledge (slug);
CREATE UNIQUE INDEX IF NOT EXISTS datasources_slug_uidx ON gratia.datasources (slug);

COMMENT ON COLUMN gratia.knowledge.slug IS
    'Stable logical id for config import/export (unique).';
COMMENT ON COLUMN gratia.datasources.slug IS
    'Stable logical id for config import/export (unique).';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS gratia.datasources_slug_uidx;
DROP INDEX IF EXISTS gratia.knowledge_slug_uidx;
ALTER TABLE gratia.datasources DROP COLUMN IF EXISTS slug;
ALTER TABLE gratia.knowledge DROP COLUMN IF EXISTS slug;
-- +goose StatementEnd
