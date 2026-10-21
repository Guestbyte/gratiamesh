-- +goose Up
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS setup_completed_at TIMESTAMPTZ,
    ADD COLUMN IF NOT EXISTS setup_intent JSONB NOT NULL DEFAULT '{}'::jsonb;

-- Existing databases skip the wizard. A fresh seed (root/root, no providers,
-- no models, no other users) keeps setup_completed_at NULL.
UPDATE gratia.app_settings
SET setup_completed_at = now()
WHERE setup_completed_at IS NULL
  AND (
    EXISTS (
      SELECT 1 FROM gratia.users
      WHERE email = 'root'
        AND password_hash <> '$argon2id$v=19$m=65536,t=1,p=4$/S3ot5KsLsMFzjPw+rlKvg$pZ+X2fwNrLJbskUvHWh9OUT4GWWgI3KV9aKkFgTEJkI'
    )
    OR EXISTS (SELECT 1 FROM gratia.llm_providers)
    OR EXISTS (SELECT 1 FROM gratia.llms)
    OR EXISTS (SELECT 1 FROM gratia.users WHERE email <> 'root')
  );
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS setup_intent,
    DROP COLUMN IF EXISTS setup_completed_at;
-- +goose StatementEnd
