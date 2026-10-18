-- +goose Up
-- +goose StatementBegin

-- Per-LLM avatar (same pattern as agents: served via /api/v1/llm/{id}/avatar).
-- avatar_storage_key points at the SeaweedFS object; avatar_url is the public
-- URL stored for direct consumption by the admin UI and chat surfaces.
ALTER TABLE gratia.llms
    ADD COLUMN IF NOT EXISTS avatar_url TEXT,
    ADD COLUMN IF NOT EXISTS avatar_storage_key TEXT;

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

ALTER TABLE gratia.llms
    DROP COLUMN IF EXISTS avatar_url,
    DROP COLUMN IF EXISTS avatar_storage_key;

-- +goose StatementEnd
