package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/ssrf"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

func init() {
	register("webhooks.summary", actionWebhooksSummary)
	register("webhooks.triggers.list", actionListWebhookTriggers)
	register("webhooks.triggers.get", actionGetWebhookTrigger)
	register("webhooks.triggers.create", actionCreateWebhookTrigger)
	register("webhooks.triggers.update", actionUpdateWebhookTrigger)
	register("webhooks.triggers.delete", actionDeleteWebhookTrigger)
	register("webhooks.triggers.rotate_secret", actionRotateWebhookTriggerSecret)
	register("webhooks.deliveries.list", actionListWebhookDeliveries)
	register("webhooks.deliveries.get", actionGetWebhookDelivery)
	register("webhooks.subscriptions.list", actionListWebhookSubscriptions)
	register("webhooks.subscriptions.get", actionGetWebhookSubscription)
	register("webhooks.subscriptions.create", actionCreateWebhookSubscription)
	register("webhooks.subscriptions.update", actionUpdateWebhookSubscription)
	register("webhooks.subscriptions.delete", actionDeleteWebhookSubscription)
	register("webhooks.subscriptions.rotate_secret", actionRotateWebhookSubscriptionSecret)
	register("webhooks.subscriptions.test", actionTestWebhookSubscription)
	register("webhooks.outbound.list", actionListWebhookOutboundDeliveries)
	register("webhooks.outbound.get", actionGetWebhookOutboundDelivery)
	register("webhooks.outbound.retry", actionRetryWebhookOutboundDelivery)
	register("webhooks.emit", actionEmitWebhookEvent)
	register("webhooks.events.list", actionListWebhookEvents)
}
func actionWebhooksSummary(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	counts, err := queries.CountWebhookTriggers(ctx)
	if err != nil {
		return "", err
	}
	del, err := queries.WebhookDeliveriesSummary24h(ctx)
	if err != nil {
		return "", err
	}
	outDel, err := queries.WebhookOutboundDeliveriesSummary24h(ctx)
	if err != nil {
		return "", err
	}
	subCounts, err := queries.CountWebhookSubscriptions(ctx)
	if err != nil {
		return "", err
	}
	return encodeJSON(map[string]any{
		"triggers_total":          counts.Total,
		"triggers_enabled":        counts.Enabled,
		"deliveries_24h":          del.Total,
		"failed_24h":              del.Failed,
		"accepted_24h":            del.Accepted,
		"succeeded_24h":           del.Succeeded,
		"rejected_24h":            del.Rejected,
		"subscriptions_total":     subCounts.Total,
		"subscriptions_enabled":   subCounts.Enabled,
		"outbound_deliveries_24h": outDel.Total,
		"outbound_failed_24h":     outDel.Failed,
		"outbound_succeeded_24h":  outDel.Succeeded,
		"outbound_pending_24h":    outDel.Pending,
	})
}

func actionListWebhookEvents(_ context.Context, _ *db.Queries, _ json.RawMessage) (string, error) {
	return encodeJSON(map[string]any{
		"events":    webhooks.AllOutboundEvents,
		"test_only": []string{webhooks.EventWebhookTest},
	})
}

func resolveWebhookTrigger(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaWebhookTrigger, error) {
	if s := strings.TrimSpace(id); s != "" {
		uid, err := uuid.Parse(s)
		if err != nil {
			return db.GratiaWebhookTrigger{}, fmt.Errorf("invalid id")
		}
		row, err := queries.GetWebhookTriggerByID(ctx, uid)
		if err != nil {
			return db.GratiaWebhookTrigger{}, fmt.Errorf("webhook trigger not found")
		}
		return row, nil
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaWebhookTrigger{}, fmt.Errorf("id or name is required")
	}
	items, err := queries.ListWebhookTriggers(ctx)
	if err != nil {
		return db.GratiaWebhookTrigger{}, err
	}
	for _, t := range items {
		if strings.EqualFold(t.Name, n) {
			return t, nil
		}
	}
	return db.GratiaWebhookTrigger{}, fmt.Errorf("webhook trigger %q not found", n)
}

func resolveWebhookSubscription(ctx context.Context, queries *db.Queries, id, name string) (db.GratiaWebhookSubscription, error) {
	if s := strings.TrimSpace(id); s != "" {
		uid, err := uuid.Parse(s)
		if err != nil {
			return db.GratiaWebhookSubscription{}, fmt.Errorf("invalid id")
		}
		row, err := queries.GetWebhookSubscriptionByID(ctx, uid)
		if err != nil {
			return db.GratiaWebhookSubscription{}, fmt.Errorf("webhook subscription not found")
		}
		return row, nil
	}
	n := strings.TrimSpace(name)
	if n == "" {
		return db.GratiaWebhookSubscription{}, fmt.Errorf("id or name is required")
	}
	items, err := queries.ListWebhookSubscriptions(ctx)
	if err != nil {
		return db.GratiaWebhookSubscription{}, err
	}
	for _, s := range items {
		if strings.EqualFold(s.Name, n) {
			return s, nil
		}
	}
	return db.GratiaWebhookSubscription{}, fmt.Errorf("webhook subscription %q not found", n)
}

func webhookTriggerSummary(t db.GratiaWebhookTrigger) map[string]any {
	m := map[string]any{
		"id":                    t.ID.String(),
		"name":                  t.Name,
		"description":           t.Description,
		"secret_prefix":         t.SecretPrefix,
		"agent_id":              t.AgentID.String(),
		"action_type":           t.ActionType,
		"message_template":      t.MessageTemplate,
		"system_prefix":         webhooks.SystemPrefixFromConfig(t.ActionConfig),
		"enabled":               t.Enabled,
		"max_body_bytes":        t.MaxBodyBytes,
		"rate_limit_per_minute": t.RateLimitPerMinute,
		"ip_allowlist":          t.IPAllowlist,
		"endpoint_path":         "/api/v1/hooks/" + t.ID.String(),
	}
	return m
}

func webhookInboundDeliverySummary(d db.GratiaWebhookDelivery, includeBody bool) map[string]any {
	m := map[string]any{
		"id":              d.ID.String(),
		"trigger_id":      d.TriggerID.String(),
		"idempotency_key": d.IdempotencyKey,
		"status":          d.Status,
		"received_at":     d.ReceivedAt.Time,
	}
	if d.HTTPStatus.Valid {
		m["http_status"] = d.HTTPStatus.Int32
	}
	if d.ErrorMessage.Valid {
		m["error_message"] = d.ErrorMessage.String
	}
	if d.AgentRunID.Valid {
		m["agent_run_id"] = d.AgentRunID.UUID.String()
	}
	if includeBody && len(d.RequestBody) > 0 {
		const max = 16 * 1024
		body := d.RequestBody
		if len(body) > max {
			body = body[:max]
			m["request_body_truncated"] = true
		}
		m["request_body"] = string(body)
	}
	return m
}

func webhookSubscriptionSummary(s db.GratiaWebhookSubscription) map[string]any {
	filters := map[string]string{}
	_ = json.Unmarshal(s.Filters, &filters)
	return map[string]any{
		"id":            s.ID.String(),
		"name":          s.Name,
		"description":   s.Description,
		"target_url":    s.TargetURL,
		"secret_prefix": s.SecretPrefix,
		"events":        s.Events,
		"filters":       filters,
		"enabled":       s.Enabled,
		"max_attempts":  s.MaxAttempts,
	}
}

func webhookOutboundDeliverySummary(d db.GratiaWebhookOutboundDelivery, includePayload bool) map[string]any {
	m := map[string]any{
		"id":              d.ID.String(),
		"subscription_id": d.SubscriptionID.String(),
		"event_type":      d.EventType,
		"event_id":        d.EventID,
		"status":          d.Status,
		"attempt_count":   d.AttemptCount,
		"created_at":      d.CreatedAt.Time,
	}
	if d.LastHTTPStatus.Valid {
		m["last_http_status"] = d.LastHTTPStatus.Int32
	}
	if d.LastError.Valid {
		m["last_error"] = d.LastError.String
	}
	if includePayload && len(d.Payload) > 0 {
		m["payload"] = json.RawMessage(d.Payload)
	}
	return m
}

func mergeWebhookActionConfig(raw json.RawMessage, systemPrefix string) ([]byte, error) {
	cfg := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
	}
	if p := strings.TrimSpace(systemPrefix); p != "" {
		cfg["system_prefix"] = p
	}
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || string(out) == "null" {
		return []byte("{}"), nil
	}
	return out, nil
}

func clearWebhookSystemPrefix(raw json.RawMessage) ([]byte, error) {
	cfg := map[string]any{}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &cfg); err != nil {
			return nil, err
		}
	}
	delete(cfg, "system_prefix")
	out, err := json.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	if len(out) == 0 || string(out) == "null" {
		return []byte("{}"), nil
	}
	return out, nil
}

func normalizeWebhookIPAllowlist(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, _, err := net.ParseCIDR(s); err == nil {
			out = append(out, s)
			continue
		}
		if ip := net.ParseIP(s); ip != nil {
			out = append(out, s)
			continue
		}
		return nil, fmt.Errorf("invalid ip_allowlist entry: %s", s)
	}
	return out, nil
}

func validateWebhookTargetURL(raw string) (string, error) {
	u := strings.TrimSpace(raw)
	if u == "" {
		return "", fmt.Errorf("target_url is required")
	}
	if err := ssrf.AssertSafeHTTPURL(u); err != nil {
		return "", fmt.Errorf("target_url blocked: %w", err)
	}
	return u, nil
}

func normalizeWebhookEvents(events []string) []string {
	out := make([]string, 0, len(events))
	seen := map[string]struct{}{}
	for _, e := range events {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		if _, ok := seen[e]; ok {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	return out
}

func encodeWebhookFilters(agentID, knowledgeID string) ([]byte, error) {
	filters := map[string]string{}
	if id := strings.TrimSpace(agentID); id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return nil, fmt.Errorf("invalid filter_agent_id")
		}
		filters["agent_id"] = id
	}
	if id := strings.TrimSpace(knowledgeID); id != "" {
		if _, err := uuid.Parse(id); err != nil {
			return nil, fmt.Errorf("invalid filter_knowledge_id")
		}
		filters["knowledge_id"] = id
	}
	return json.Marshal(filters)
}

func currentUserUUID(ctx context.Context) (uuid.UUID, error) {
	uid, err := auth.CurrentUserID(ctx)
	if err != nil {
		return uuid.Nil, err
	}
	id, err := uuid.Parse(uid)
	if err != nil {
		return uuid.Nil, err
	}
	return id, nil
}
