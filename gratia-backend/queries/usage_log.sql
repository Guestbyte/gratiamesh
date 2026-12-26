-- name: InsertUsageLog :one
INSERT INTO gratia.usage_log (
    user_id, llm_id, provider_id, model, operation, tokens_in, tokens_out,
    latency_ms, metadata, status_code, source, agent_id, cost_estimate, run_id, cost_center
)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING *;

-- name: GetUsagePricingContext :one
SELECT
    COALESCE(a.cost_center, '')::text AS cost_center,
    COALESCE(l.provider, '')::text AS provider,
    COALESCE(l.model_name, '')::text AS model_name,
    COALESCE(l.name, '')::text AS llm_name,
    COALESCE((SELECT s.model_prices FROM gratia.app_settings s LIMIT 1), '{}'::jsonb)::jsonb AS model_prices
FROM (SELECT 1) one
LEFT JOIN gratia.agents a ON a.id = sqlc.narg('agent_id')::uuid
LEFT JOIN gratia.llms l ON l.id = COALESCE(sqlc.narg('llm_id')::uuid, a.llm_id);

-- name: ListRecentUsageLog :many
SELECT ul.*, u.email AS user_email, u.name AS user_name
FROM gratia.usage_log ul
JOIN gratia.users u ON u.id = ul.user_id
WHERE ul.operation = 'chat'
ORDER BY ul.created_at DESC
LIMIT $1;

-- name: GetUsageLogByID :one
SELECT ul.*, u.email AS user_email, u.name AS user_name
FROM gratia.usage_log ul
JOIN gratia.users u ON u.id = ul.user_id
WHERE ul.id = $1;

-- name: ListUsageLogByLLM :many
SELECT ul.*, u.email AS user_email, u.name AS user_name
FROM gratia.usage_log ul
JOIN gratia.users u ON u.id = ul.user_id
WHERE ul.llm_id = $1
ORDER BY ul.created_at DESC
LIMIT $2;

-- name: ListUsageLogByUser :many
SELECT ul.*, u.email AS user_email, u.name AS user_name
FROM gratia.usage_log ul
JOIN gratia.users u ON u.id = ul.user_id
WHERE ul.user_id = $1 AND ul.operation = 'chat'
ORDER BY ul.created_at DESC
LIMIT $2;

-- name: UsageStatsByLLM :one
SELECT
    COUNT(*)::bigint AS total_requests,
    COALESCE(SUM(ul.tokens_in), 0)::bigint AS tokens_in,
    COALESCE(SUM(ul.tokens_out), 0)::bigint AS tokens_out,
    COALESCE(SUM(ul.tokens_in + ul.tokens_out), 0)::bigint AS tokens_total,
    COUNT(DISTINCT ul.user_id)::bigint AS unique_users
FROM gratia.usage_log ul
WHERE ul.llm_id = $1;

-- name: UsageStatsByUser :one
SELECT
    COUNT(*)::bigint AS total_requests,
    COALESCE(SUM(ul.tokens_in), 0)::bigint AS tokens_in,
    COALESCE(SUM(ul.tokens_out), 0)::bigint AS tokens_out,
    COALESCE(SUM(ul.tokens_in + ul.tokens_out), 0)::bigint AS tokens_total,
    COUNT(DISTINCT NULLIF(ul.model, ''))::bigint AS unique_models
FROM gratia.usage_log ul
WHERE ul.user_id = $1 AND ul.operation = 'chat';

-- name: UsageStatsChatGlobal :one
SELECT
    COUNT(*)::bigint AS total_requests,
    COALESCE(SUM(tokens_in), 0)::bigint AS tokens_in,
    COALESCE(SUM(tokens_out), 0)::bigint AS tokens_out,
    COALESCE(SUM(tokens_in + tokens_out), 0)::bigint AS tokens_total,
    COUNT(DISTINCT user_id)::bigint AS unique_users
FROM gratia.usage_log
WHERE operation = 'chat' AND source = 'raw';

-- name: CountUsageLogChatSince :one
SELECT COUNT(*)::bigint FROM gratia.usage_log
WHERE operation = 'chat' AND created_at >= $1;

-- name: SumUsageTokensChatSince :one
SELECT COALESCE(SUM(tokens_in + tokens_out), 0)::bigint FROM gratia.usage_log
WHERE operation = 'chat' AND created_at >= $1;

-- name: SumUsageTokensForUserSince :one
SELECT COALESCE(SUM(tokens_in + tokens_out), 0)::bigint FROM gratia.usage_log
WHERE user_id = $1 AND operation = 'chat' AND created_at >= $2;

-- name: SumUsageTokensForLLMSince :one
SELECT COALESCE(SUM(tokens_in + tokens_out), 0)::bigint FROM gratia.usage_log
WHERE llm_id = $1 AND operation = 'chat' AND created_at >= $2;

-- name: SumUsageTokensForAgentSince :one
SELECT COALESCE(SUM(tokens_in + tokens_out), 0)::bigint FROM gratia.usage_log
WHERE agent_id = $1 AND operation = 'chat' AND created_at >= $2;

-- name: UsageStatsChatAllGlobal :one
SELECT
    COUNT(*)::bigint AS total_requests,
    COALESCE(SUM(tokens_in), 0)::bigint AS tokens_in,
    COALESCE(SUM(tokens_out), 0)::bigint AS tokens_out,
    COALESCE(SUM(tokens_in + tokens_out), 0)::bigint AS tokens_total,
    COUNT(DISTINCT user_id)::bigint AS unique_users
FROM gratia.usage_log
WHERE operation = 'chat';

-- name: UsageStatsChatWindow :one
SELECT
    COUNT(*)::bigint AS total_requests,
    COALESCE(SUM(tokens_in), 0)::bigint AS tokens_in,
    COALESCE(SUM(tokens_out), 0)::bigint AS tokens_out,
    COALESCE(SUM(tokens_in + tokens_out), 0)::bigint AS tokens_total,
    COUNT(DISTINCT user_id)::bigint AS unique_users,
    COALESCE(AVG(latency_ms) FILTER (WHERE latency_ms IS NOT NULL), 0)::float8 AS avg_latency_ms,
    COUNT(*) FILTER (WHERE status_code IS NOT NULL AND status_code >= 400)::bigint AS error_count
FROM gratia.usage_log
WHERE operation = 'chat' AND source = $2 AND created_at >= $1;

-- name: UsageStatsChatWindowAll :one
SELECT
    COUNT(*)::bigint AS total_requests,
    COALESCE(SUM(tokens_in), 0)::bigint AS tokens_in,
    COALESCE(SUM(tokens_out), 0)::bigint AS tokens_out,
    COALESCE(SUM(tokens_in + tokens_out), 0)::bigint AS tokens_total,
    COUNT(DISTINCT user_id)::bigint AS unique_users,
    COALESCE(AVG(latency_ms) FILTER (WHERE latency_ms IS NOT NULL), 0)::float8 AS avg_latency_ms,
    COUNT(*) FILTER (WHERE status_code IS NOT NULL AND status_code >= 400)::bigint AS error_count
FROM gratia.usage_log
WHERE operation = 'chat' AND created_at >= $1;

-- name: TopLLMsByUsageSince :many
SELECT
    l.id AS llm_id,
    l.name AS llm_name,
    l.provider,
    COUNT(*)::bigint AS total_requests,
    COALESCE(SUM(ul.tokens_in + ul.tokens_out), 0)::bigint AS tokens_total
FROM gratia.usage_log ul
JOIN gratia.llms l ON l.id = ul.llm_id
WHERE ul.operation = 'chat' AND ul.created_at >= $1
GROUP BY l.id, l.name, l.provider
ORDER BY tokens_total DESC
LIMIT $2;

-- name: TopUsersByUsageSince :many
SELECT
    u.id AS user_id,
    COALESCE(NULLIF(TRIM(u.name), ''), u.email) AS user_label,
    u.email AS user_email,
    COUNT(*)::bigint AS total_requests,
    COALESCE(SUM(ul.tokens_in + ul.tokens_out), 0)::bigint AS tokens_total
FROM gratia.usage_log ul
JOIN gratia.users u ON u.id = ul.user_id
WHERE ul.operation = 'chat' AND ul.created_at >= $1
GROUP BY u.id, u.name, u.email
ORDER BY tokens_total DESC
LIMIT $2;

-- name: UsageTokensByDaySince :many
SELECT
    (date_trunc('day', ul.created_at AT TIME ZONE 'UTC'))::date AS day,
    COUNT(*)::bigint AS requests,
    COALESCE(SUM(ul.tokens_in), 0)::bigint AS tokens_in,
    COALESCE(SUM(ul.tokens_out), 0)::bigint AS tokens_out,
    COALESCE(SUM(ul.tokens_in + ul.tokens_out), 0)::bigint AS tokens_total
FROM gratia.usage_log ul
WHERE ul.operation = 'chat' AND ul.created_at >= sqlc.arg('created_at')
GROUP BY 1
ORDER BY 1;
