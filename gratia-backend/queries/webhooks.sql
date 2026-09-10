-- name: CreateWebhookTrigger :one
INSERT INTO gratia.webhook_triggers (
    name, description, secret_hash, secret_enc, secret_prefix,
    agent_id, action_type, message_template, action_config,
    enabled, max_body_bytes, rate_limit_per_minute, ip_allowlist, created_by
) VALUES (
    sqlc.arg(name),
    sqlc.arg(description),
    sqlc.arg(secret_hash),
    sqlc.arg(secret_enc),
    sqlc.arg(secret_prefix),
    sqlc.arg(agent_id),
    sqlc.arg(action_type),
    sqlc.arg(message_template),
    sqlc.arg(action_config),
    sqlc.arg(enabled),
    sqlc.arg(max_body_bytes),
    sqlc.arg(rate_limit_per_minute),
    sqlc.arg(ip_allowlist)::inet[],
    sqlc.arg(created_by)
)
RETURNING *;

-- name: GetWebhookTriggerByID :one
SELECT * FROM gratia.webhook_triggers WHERE id = $1;

-- name: ListWebhookTriggers :many
SELECT * FROM gratia.webhook_triggers
ORDER BY name;

-- name: UpdateWebhookTrigger :one
UPDATE gratia.webhook_triggers
SET
    name = sqlc.arg(name),
    description = sqlc.arg(description),
    agent_id = sqlc.arg(agent_id),
    action_type = sqlc.arg(action_type),
    message_template = sqlc.arg(message_template),
    action_config = sqlc.arg(action_config),
    enabled = sqlc.arg(enabled),
    max_body_bytes = sqlc.arg(max_body_bytes),
    rate_limit_per_minute = sqlc.arg(rate_limit_per_minute),
    ip_allowlist = sqlc.arg(ip_allowlist)::inet[],
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: RotateWebhookTriggerSecret :one
UPDATE gratia.webhook_triggers
SET
    secret_hash = $2,
    secret_enc = $3,
    secret_prefix = $4,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteWebhookTrigger :exec
DELETE FROM gratia.webhook_triggers WHERE id = $1;

-- name: InsertWebhookDelivery :one
INSERT INTO gratia.webhook_deliveries (
    trigger_id, idempotency_key, status, http_status,
    request_headers, request_body, error_message, agent_run_id
) VALUES (
    $1, $2, $3, $4, $5, $6, $7, $8
)
RETURNING *;

-- name: GetWebhookDeliveryByID :one
SELECT * FROM gratia.webhook_deliveries WHERE id = $1;

-- name: GetWebhookDeliveryByIdempotency :one
SELECT * FROM gratia.webhook_deliveries
WHERE trigger_id = $1 AND idempotency_key = $2;

-- name: ListWebhookDeliveriesByTrigger :many
SELECT * FROM gratia.webhook_deliveries
WHERE trigger_id = $1
ORDER BY received_at DESC
LIMIT $2 OFFSET $3;

-- name: CountWebhookDeliveriesByTrigger :one
SELECT COUNT(*)::bigint FROM gratia.webhook_deliveries
WHERE trigger_id = $1;

-- name: UpdateWebhookDeliveryStatus :one
UPDATE gratia.webhook_deliveries
SET
    status = sqlc.arg(status),
    http_status = COALESCE(sqlc.narg(http_status), http_status),
    error_message = COALESCE(sqlc.narg(error_message), error_message),
    agent_run_id = COALESCE(sqlc.narg(agent_run_id), agent_run_id),
    result_text = COALESCE(sqlc.narg(result_text), result_text),
    completed_at = CASE
        WHEN sqlc.arg(status) IN ('succeeded', 'failed', 'rejected') THEN now()
        ELSE completed_at
    END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: WebhookDeliveriesSummary24h :one
SELECT
    COUNT(*)::bigint AS total,
    COUNT(*) FILTER (WHERE status = 'failed')::bigint AS failed,
    COUNT(*) FILTER (WHERE status = 'accepted')::bigint AS accepted,
    COUNT(*) FILTER (WHERE status = 'succeeded')::bigint AS succeeded,
    COUNT(*) FILTER (WHERE status = 'rejected')::bigint AS rejected
FROM gratia.webhook_deliveries
WHERE received_at >= now() - interval '24 hours';

-- name: CountWebhookTriggers :one
SELECT
    COUNT(*)::bigint AS total,
    COUNT(*) FILTER (WHERE enabled)::bigint AS enabled
FROM gratia.webhook_triggers;
