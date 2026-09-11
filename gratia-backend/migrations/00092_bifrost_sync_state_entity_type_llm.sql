-- +goose Up
-- +goose StatementBegin

-- bifrost_sync_state was created with entity_type IN ('provider', 'key'),
-- but the Bifrost reconciler tracks sync per gratia.llms row as 'llm'
-- (each LLM maps to one Bifrost provider key). Without 'llm' in the CHECK,
-- CreateBifrostSyncState / UpdateBifrostSyncState fail on every reconcile.

ALTER TABLE gratia.bifrost_sync_state
    DROP CONSTRAINT IF EXISTS bifrost_sync_state_entity_type_check;

ALTER TABLE gratia.bifrost_sync_state
    ADD CONSTRAINT bifrost_sync_state_entity_type_check
    CHECK (entity_type IN ('provider', 'key', 'llm'));

-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin

-- Rows with entity_type='llm' would violate the old CHECK; clear them first.
DELETE FROM gratia.bifrost_sync_state WHERE entity_type = 'llm';

ALTER TABLE gratia.bifrost_sync_state
    DROP CONSTRAINT IF EXISTS bifrost_sync_state_entity_type_check;

ALTER TABLE gratia.bifrost_sync_state
    ADD CONSTRAINT bifrost_sync_state_entity_type_check
    CHECK (entity_type IN ('provider', 'key'));

-- +goose StatementEnd
