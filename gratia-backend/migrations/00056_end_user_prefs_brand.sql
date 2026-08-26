-- +goose Up
-- +goose StatementBegin
-- End-user chat (docs/PLAN_END_USER_CHAT.md) phases P0–P2.
-- P1: per-user preferences (theme, locale, default_agent_id).
ALTER TABLE gratia.users
    ADD COLUMN IF NOT EXISTS preferences JSONB NOT NULL DEFAULT '{}'::jsonb;

COMMENT ON COLUMN gratia.users.preferences IS
    'End-user chat preferences (theme, locale, default_agent_id). See docs/PLAN_END_USER_CHAT.md P1.';

-- P2: brand pack — color tokens + "Powered by GratiaMesh" toggle on the chat UI.
ALTER TABLE gratia.app_settings
    ADD COLUMN IF NOT EXISTS brand_theme JSONB NOT NULL DEFAULT '{}'::jsonb,
    ADD COLUMN IF NOT EXISTS show_powered_by BOOLEAN NOT NULL DEFAULT true;

COMMENT ON COLUMN gratia.app_settings.brand_theme IS
    'White-label theme tokens (primary/accent/radius). See docs/PLAN_END_USER_CHAT.md P2.';
COMMENT ON COLUMN gratia.app_settings.show_powered_by IS
    'When true the end-user chat shows a "Powered by GratiaMesh" label.';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE gratia.app_settings
    DROP COLUMN IF EXISTS show_powered_by,
    DROP COLUMN IF EXISTS brand_theme;
ALTER TABLE gratia.users
    DROP COLUMN IF EXISTS preferences;
-- +goose StatementEnd
