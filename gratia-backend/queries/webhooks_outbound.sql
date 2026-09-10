-- name: CreateWebhookSubscription :one
INSERT INTO gratia.webhook_subscriptions (
    name, description, target_url,
    secret_hash, secret_enc, secret_prefix,
    events, filters, enabled, max_attempts, created_by
) VALUES (
    sqlc.arg(name),
    sqlc.arg(description),
    sqlc.arg(target_url),
    sqlc.arg(secret_hash),
    sqlc.arg(secret_enc),
    sqlc.arg(secret_prefix),
    sqlc.arg(events)::text[],
    sqlc.arg(filters),
    sqlc.arg(enabled),
    sqlc.arg(max_attempts),
    sqlc.arg(created_by)
)
RETURNING *;

-- name: GetWebhookSubscriptionByID :one
SELECT * FROM gratia.webhook_subscriptions WHERE id = $1;

-- name: ListWebhookSubscriptions :many
SELECT * FROM gratia.webhook_subscriptions
ORDER BY name;

-- name: ListEnabledWebhookSubscriptionsByEvent :many
SELECT * FROM gratia.webhook_subscriptions
WHERE enabled = true
  AND sqlc.arg(event_type)::text = ANY (events)
ORDER BY name;

-- name: UpdateWebhookSubscription :one
UPDATE gratia.webhook_subscriptions
SET
    name = sqlc.arg(name),
    description = sqlc.arg(description),
    target_url = sqlc.arg(target_url),
    events = sqlc.arg(events)::text[],
    filters = sqlc.arg(filters),
    enabled = sqlc.arg(enabled),
    max_attempts = sqlc.arg(max_attempts),
    updated_at = now()
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: RotateWebhookSubscriptionSecret :one
UPDATE gratia.webhook_subscriptions
SET
    secret_hash = $2,
    secret_enc = $3,
    secret_prefix = $4,
    updated_at = now()
WHERE id = $1
RETURNING *;

-- name: DeleteWebhookSubscription :exec
DELETE FROM gratia.webhook_subscriptions WHERE id = $1;

-- name: CountWebhookSubscriptions :one
SELECT
    COUNT(*)::bigint AS total,
    COUNT(*) FILTER (WHERE enabled)::bigint AS enabled
FROM gratia.webhook_subscriptions;

-- name: InsertWebhookOutboundDelivery :one
INSERT INTO gratia.webhook_outbound_deliveries (
    subscription_id, event_type, event_id, payload, status, next_attempt_at
) VALUES (
    $1, $2, $3, $4, 'pending', now()
)
ON CONFLICT (subscription_id, event_type, event_id) DO UPDATE
SET status = gratia.webhook_outbound_deliveries.status
RETURNING *;

-- name: GetWebhookOutboundDeliveryByID :one
SELECT * FROM gratia.webhook_outbound_deliveries WHERE id = $1;

-- name: ListWebhookOutboundDeliveriesBySubscription :many
SELECT * FROM gratia.webhook_outbound_deliveries
WHERE subscription_id = $1
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountWebhookOutboundDeliveriesBySubscription :one
SELECT COUNT(*)::bigint FROM gratia.webhook_outbound_deliveries
WHERE subscription_id = $1;

-- name: MarkWebhookOutboundDeliveryDelivering :one
UPDATE gratia.webhook_outbound_deliveries
SET
    status = 'delivering',
    attempt_count = attempt_count + 1
WHERE id = $1
  AND status IN ('pending', 'failed')
RETURNING *;

-- name: MarkWebhookOutboundDeliverySucceeded :one
UPDATE gratia.webhook_outbound_deliveries
SET
    status = 'succeeded',
    last_http_status = sqlc.arg(last_http_status),
    last_error = NULL,
    completed_at = now(),
    next_attempt_at = NULL
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: MarkWebhookOutboundDeliveryFailed :one
UPDATE gratia.webhook_outbound_deliveries
SET
    status = sqlc.arg(status),
    last_http_status = sqlc.narg(last_http_status),
    last_error = sqlc.narg(last_error),
    next_attempt_at = sqlc.narg(next_attempt_at),
    completed_at = CASE
        WHEN sqlc.arg(status) = 'dead' THEN now()
        ELSE completed_at
    END
WHERE id = sqlc.arg(id)
RETURNING *;

-- name: ResetWebhookOutboundDeliveryForRetry :one
UPDATE gratia.webhook_outbound_deliveries
SET
    status = 'pending',
    last_error = NULL,
    next_attempt_at = now(),
    completed_at = NULL
WHERE id = $1
  AND status IN ('failed', 'dead')
RETURNING *;

-- name: WebhookOutboundDeliveriesSummary24h :one
SELECT
    COUNT(*)::bigint AS total,
    COUNT(*) FILTER (WHERE status = 'succeeded')::bigint AS succeeded,
    COUNT(*) FILTER (WHERE status IN ('failed', 'dead'))::bigint AS failed,
    COUNT(*) FILTER (WHERE status IN ('pending', 'delivering'))::bigint AS pending
FROM gratia.webhook_outbound_deliveries
WHERE created_at >= now() - interval '24 hours';
