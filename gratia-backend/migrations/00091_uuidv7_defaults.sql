-- +goose Up
-- PostgreSQL 18: time-ordered UUID defaults for append-heavy tables (PLAN_POSTGRES_18 fase C).
-- Existing rows keep v4 PKs; only new inserts use uuidv7(). Inserts omit id → DB default applies.
-- background_jobs stays BIGSERIAL (unchanged).

ALTER TABLE gratia.chat_messages
  ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE gratia.usage_log
  ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE gratia.knowledge_chunks
  ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE gratia.audit_events
  ALTER COLUMN id SET DEFAULT uuidv7();

ALTER TABLE gratia.tool_invocations
  ALTER COLUMN id SET DEFAULT uuidv7();

-- +goose Down
ALTER TABLE gratia.chat_messages
  ALTER COLUMN id SET DEFAULT gen_random_uuid();

ALTER TABLE gratia.usage_log
  ALTER COLUMN id SET DEFAULT gen_random_uuid();

ALTER TABLE gratia.knowledge_chunks
  ALTER COLUMN id SET DEFAULT gen_random_uuid();

ALTER TABLE gratia.audit_events
  ALTER COLUMN id SET DEFAULT gen_random_uuid();

ALTER TABLE gratia.tool_invocations
  ALTER COLUMN id SET DEFAULT gen_random_uuid();
