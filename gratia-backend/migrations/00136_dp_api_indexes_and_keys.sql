-- +goose Up
-- Governed DP API Phase 1: scoped API keys and pg_trgm support for opt-in text search indexes.

-- +goose StatementBegin
ALTER TABLE gratia.api_keys
    ADD COLUMN IF NOT EXISTS scopes TEXT[];

ALTER TABLE gratia.api_keys
    ADD COLUMN IF NOT EXISTS allowed_dp_ids UUID[];

DO $$
BEGIN
    CREATE EXTENSION IF NOT EXISTS pg_trgm;
EXCEPTION WHEN insufficient_privilege OR undefined_file THEN
    RAISE NOTICE 'pg_trgm extension unavailable; trgm indexes will be skipped';
END
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.api_keys DROP COLUMN IF EXISTS allowed_dp_ids;
ALTER TABLE gratia.api_keys DROP COLUMN IF EXISTS scopes;
-- +goose StatementEnd
