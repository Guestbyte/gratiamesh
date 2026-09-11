-- +goose Up
-- +goose StatementBegin

-- Consolidate per-model API keys into shared provider credentials.
--
-- New invariant: gratia.llms no longer carries secrets. Every LLM's upstream
-- key lives in exactly one row of gratia.llm_providers (matched by provider
-- name). This migration:
--   1. Groups existing gratia.llms.api_key values by (provider, api_key).
--   2. Creates one llm_providers credential per distinct key. The majority
--      key keeps the plain provider name (e.g. 'openrouter'); minority keys
--      get a '-<first model name>' suffixed credential (e.g. 'openrouter-glm').
--   3. Repoints llms.provider for minority-key models to the suffixed
--      credential so resolution keeps working after llms.api_key is dropped.
--   4. Drops gratia.llms.api_key.

-- Step 1+2+3: create credentials per distinct key and repoint minority models.
WITH ranked AS (
    SELECT
        l.provider AS prov,
        l.api_key  AS key,
        count(*)   AS n_models,
        row_number() OVER (PARTITION BY l.provider ORDER BY count(*) DESC, min(l.name)) AS rn
    FROM gratia.llms l
    WHERE l.api_key IS NOT NULL AND btrim(l.api_key) <> ''
    GROUP BY l.provider, l.api_key
),
chosen AS (
    SELECT prov, key,
           CASE WHEN rn = 1 THEN prov
                ELSE prov || '-' || split_part(
                     (SELECT min(l2.name) FROM gratia.llms l2
                       WHERE l2.provider = ranked.prov AND btrim(l2.api_key) = ranked.key), '/', 2)
           END AS cred_name
    FROM ranked
)
INSERT INTO gratia.llm_providers (name, kind, config, enabled, api_key)
SELECT c.cred_name, c.prov, '{}'::jsonb, true, c.key
FROM chosen c
WHERE NOT EXISTS (
    SELECT 1 FROM gratia.llm_providers lp
    WHERE lower(lp.name) = lower(c.cred_name)
)
ON CONFLICT (name) DO UPDATE
    SET api_key = EXCLUDED.api_key,
        enabled = true,
        updated_at = now();

-- Repoint models whose key was NOT the majority key for their provider.
WITH ranked AS (
    SELECT
        l.provider AS prov,
        l.api_key  AS key,
        count(*)   AS n_models,
        row_number() OVER (PARTITION BY l.provider ORDER BY count(*) DESC, min(l.name)) AS rn
    FROM gratia.llms l
    WHERE l.api_key IS NOT NULL AND btrim(l.api_key) <> ''
    GROUP BY l.provider, l.api_key
),
chosen AS (
    SELECT prov, key, n_models, rn,
           CASE WHEN rn = 1 THEN prov
                ELSE prov || '-' || split_part(
                     (SELECT min(l2.name) FROM gratia.llms l2
                       WHERE l2.provider = ranked.prov AND btrim(l2.api_key) = ranked.key), '/', 2)
           END AS cred_name
    FROM ranked
)
UPDATE gratia.llms l
SET provider = c.cred_name
FROM chosen c
WHERE btrim(coalesce(l.api_key, '')) = c.key
  AND l.provider = c.prov
  AND c.rn > 1;

-- Step 4: secrets no longer live on models.
ALTER TABLE gratia.llms DROP COLUMN IF EXISTS api_key;

COMMENT ON TABLE gratia.llm_providers IS
    'Shared upstream provider credentials. The ONLY place API keys live; gratia.llms rows inherit by provider name.';

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Restoring per-model keys is not possible (originals were dropped).
-- Re-add the column so the old schema shape still works.
ALTER TABLE gratia.llms ADD COLUMN IF NOT EXISTS api_key TEXT;
COMMENT ON COLUMN gratia.llms.api_key IS 'deprecated; provider credentials (gratia.llm_providers) hold the key.';

-- +goose StatementEnd
