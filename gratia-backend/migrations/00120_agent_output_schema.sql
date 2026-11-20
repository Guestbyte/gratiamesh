-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.agents
  ADD COLUMN IF NOT EXISTS output_schema JSONB;

COMMENT ON COLUMN gratia.agents.output_schema IS
  'Optional JSON Schema (Draft 2020-12) validated against the final assistant answer. NULL/empty = off.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.agents DROP COLUMN IF EXISTS output_schema;
-- +goose StatementEnd
