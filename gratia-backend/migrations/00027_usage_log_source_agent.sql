-- +goose Up
-- +goose StatementBegin
-- Allow 'agent' as a usage_log source so the dashboard's Recent Activity
-- surfaces requests routed through /v1/chat/completions → runAgentChatCompletions
-- (e.g. RooCode calling model="agent:chat-assistant"). The previous check
-- only allowed 'raw' and 'session', which silently dropped agent-side inserts
-- due to errors swallowed in insertUsageLog.
ALTER TABLE gratia.usage_log
    DROP CONSTRAINT IF EXISTS usage_log_source_check;
ALTER TABLE gratia.usage_log
    ADD CONSTRAINT usage_log_source_check
    CHECK (source IN ('raw', 'session', 'agent'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DELETE FROM gratia.usage_log WHERE source = 'agent';
ALTER TABLE gratia.usage_log
    DROP CONSTRAINT IF EXISTS usage_log_source_check;
ALTER TABLE gratia.usage_log
    ADD CONSTRAINT usage_log_source_check
    CHECK (source IN ('raw', 'session'));
-- +goose StatementEnd