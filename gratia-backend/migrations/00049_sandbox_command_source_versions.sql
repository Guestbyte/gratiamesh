-- +goose Up
-- +goose StatementBegin
-- Up to 3 previous source_code snapshots for sandbox commands (admin recover).
ALTER TABLE gratia.sandbox_commands
    ADD COLUMN IF NOT EXISTS source_versions JSONB NOT NULL DEFAULT '[]'::jsonb;

COMMENT ON COLUMN gratia.sandbox_commands.source_versions IS
    'JSON array of previous source snapshots: [{version, sourceCode, savedAt}], newest first, max 3.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.sandbox_commands
    DROP COLUMN IF EXISTS source_versions;
-- +goose StatementEnd
