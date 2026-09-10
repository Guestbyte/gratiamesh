package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/jobqueue"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

func actionListWebhookSubscriptions(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	items, err := queries.ListWebhookSubscriptions(ctx)
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, 0, len(items))
	for _, s := range items {
		out = append(out, webhookSubscriptionSummary(s))
	}
	return encodeJSON(map[string]any{"items": out, "count": len(out)})
}

func actionGetWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	s, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	return encodeJSON(webhookSubscriptionSummary(s))
}

func actionCreateWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name        string   `json:"name"`
		Description string   `json:"description"`
		TargetURL   string   `json:"target_url"`
		Events      []string `json:"events"`
		FilterAgent string   `json:"filter_agent_id"`
		FilterKnow  string   `json:"filter_knowledge_id"`
		Enabled     *bool    `json:"enabled"`
		MaxAttempts *int32   `json:"max_attempts"`
		Confirm     bool     `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	targetURL, err := webhooks.ValidateTargetURL(params.TargetURL)
	if err != nil {
		return "", err
	}
	events := normalizeWebhookEvents(params.Events)
	if err := webhooks.ValidateSubscriptionEvents(events); err != nil {
		return "", err
	}
	filters, err := encodeWebhookFilters(params.FilterAgent, params.FilterKnow)
	if err != nil {
		return "", err
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	maxAttempts := int32(8)
	if params.MaxAttempts != nil && *params.MaxAttempts > 0 {
		maxAttempts = *params.MaxAttempts
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		return "", err
	}
	adminID, _ := currentUserUUID(ctx)
	row, err := queries.CreateWebhookSubscription(ctx, db.CreateWebhookSubscriptionParams{
		Name: name, Description: strings.TrimSpace(params.Description),
		TargetURL: targetURL, SecretHash: sec.Hash, SecretEnc: sec.Enc, SecretPrefix: sec.Prefix,
		Events: events, Filters: filters, Enabled: enabled, MaxAttempts: maxAttempts,
		CreatedBy: uuid.NullUUID{UUID: adminID, Valid: adminID != uuid.Nil},
	})
	if err != nil {
		return "", fmt.Errorf("create webhook subscription: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "created outbound webhook subscription via platform assistant",
	})
	pub := webhookSubscriptionSummary(row)
	pub["secret"] = sec.Plain
	return encodeJSON(map[string]any{"created": true, "subscription": pub})
}

func actionUpdateWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID          string    `json:"id"`
		Name        string    `json:"name"`
		NewName     *string   `json:"new_name"`
		Description *string   `json:"description"`
		TargetURL   *string   `json:"target_url"`
		Events      *[]string `json:"events"`
		FilterAgent *string   `json:"filter_agent_id"`
		FilterKnow  *string   `json:"filter_knowledge_id"`
		Enabled     *bool     `json:"enabled"`
		MaxAttempts *int32    `json:"max_attempts"`
		Confirm     bool      `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.update"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	name := existing.Name
	if params.NewName != nil {
		name = strings.TrimSpace(*params.NewName)
		if name == "" {
			return "", fmt.Errorf("new_name is required when set")
		}
	}
	desc := existing.Description
	if params.Description != nil {
		desc = strings.TrimSpace(*params.Description)
	}
	targetURL := existing.TargetURL
	if params.TargetURL != nil {
		targetURL, err = webhooks.ValidateTargetURL(*params.TargetURL)
		if err != nil {
			return "", err
		}
	}
	events := existing.Events
	if params.Events != nil {
		events = normalizeWebhookEvents(*params.Events)
		if err := webhooks.ValidateSubscriptionEvents(events); err != nil {
			return "", err
		}
	}
	filters := existing.Filters
	if params.FilterAgent != nil || params.FilterKnow != nil {
		cur := map[string]string{}
		_ = json.Unmarshal(existing.Filters, &cur)
		agent := cur["agent_id"]
		know := cur["knowledge_id"]
		if params.FilterAgent != nil {
			agent = *params.FilterAgent
		}
		if params.FilterKnow != nil {
			know = *params.FilterKnow
		}
		filters, err = encodeWebhookFilters(agent, know)
		if err != nil {
			return "", err
		}
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	maxAttempts := existing.MaxAttempts
	if params.MaxAttempts != nil && *params.MaxAttempts > 0 {
		maxAttempts = *params.MaxAttempts
	}
	row, err := queries.UpdateWebhookSubscription(ctx, db.UpdateWebhookSubscriptionParams{
		ID: existing.ID, Name: name, Description: desc, TargetURL: targetURL,
		Events: events, Filters: filters, Enabled: enabled, MaxAttempts: maxAttempts,
	})
	if err != nil {
		return "", fmt.Errorf("update webhook subscription: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "updated outbound webhook subscription via platform assistant",
	})
	return encodeJSON(map[string]any{"updated": true, "subscription": webhookSubscriptionSummary(row)})
}

func actionDeleteWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.delete"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if err := queries.DeleteWebhookSubscription(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete webhook subscription: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "webhook_subscription",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted outbound webhook subscription via platform assistant",
	})
	return encodeJSON(map[string]any{"deleted": true, "id": existing.ID.String(), "name": existing.Name})
}

func actionRotateWebhookSubscriptionSecret(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.rotate_secret"); err != nil {
		return "", err
	}
	existing, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	sec, err := webhooks.GenerateSecret()
	if err != nil {
		return "", err
	}
	row, err := queries.RotateWebhookSubscriptionSecret(ctx, db.RotateWebhookSubscriptionSecretParams{
		ID: existing.ID, SecretHash: sec.Hash, SecretEnc: sec.Enc, SecretPrefix: sec.Prefix,
	})
	if err != nil {
		return "", fmt.Errorf("rotate subscription secret: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "rotate_secret", ResourceType: "webhook_subscription",
		ResourceID: row.ID.String(), ResourceName: row.Name,
		Summary: "rotated outbound webhook secret via platform assistant",
	})
	pub := webhookSubscriptionSummary(row)
	pub["secret"] = sec.Plain
	return encodeJSON(map[string]any{"rotated": true, "subscription": pub})
}

func actionTestWebhookSubscription(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.subscriptions.test"); err != nil {
		return "", err
	}
	sub, err := resolveWebhookSubscription(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	if !sub.Enabled {
		return "", fmt.Errorf("subscription is disabled")
	}
	if err := webhooks.EmitSubscriptionTest(ctx, queries, sub.ID); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "test", ResourceType: "webhook_subscription",
		ResourceID: sub.ID.String(), ResourceName: sub.Name,
		Summary: "queued webhook.test delivery via platform assistant",
	})
	return encodeJSON(map[string]any{"accepted": true, "subscription_id": sub.ID.String(), "event": webhooks.EventWebhookTest})
}

func actionListWebhookOutboundDeliveries(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		SubscriptionID string `json:"subscription_id"`
		Name           string `json:"name"`
		Limit          int32  `json:"limit"`
		Offset         int32  `json:"offset"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	sub, err := resolveWebhookSubscription(ctx, queries, params.SubscriptionID, params.Name)
	if err != nil {
		return "", err
	}
	limit := params.Limit
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	offset := params.Offset
	if offset < 0 {
		offset = 0
	}
	rows, err := queries.ListWebhookOutboundDeliveriesBySubscription(ctx, db.ListWebhookOutboundDeliveriesBySubscriptionParams{
		SubscriptionID: sub.ID, Limit: limit, Offset: offset,
	})
	if err != nil {
		return "", err
	}
	out := make([]map[string]any, 0, len(rows))
	for _, d := range rows {
		out = append(out, webhookOutboundDeliverySummary(d, false))
	}
	return encodeJSON(map[string]any{"items": out, "count": len(out), "subscription_id": sub.ID.String()})
}

func actionGetWebhookOutboundDelivery(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("invalid id")
	}
	row, err := queries.GetWebhookOutboundDeliveryByID(ctx, id)
	if err != nil {
		return "", fmt.Errorf("outbound delivery not found")
	}
	return encodeJSON(webhookOutboundDeliverySummary(row, true))
}

func actionRetryWebhookOutboundDelivery(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.outbound.retry"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("invalid id")
	}
	delivery, err := queries.ResetWebhookOutboundDeliveryForRetry(ctx, id)
	if err != nil {
		return "", fmt.Errorf("delivery cannot be retried")
	}
	sub, err := queries.GetWebhookSubscriptionByID(ctx, delivery.SubscriptionID)
	if err != nil {
		return "", err
	}
	if err := jobqueue.EnqueueWithOpts(ctx, queries, jobqueue.KindWebhookDelivery, map[string]uuid.UUID{
		"delivery_id": delivery.ID,
	}, sub.MaxAttempts, jobqueue.EnqueueOpts{DedupeKey: "webhook:" + delivery.ID.String()}); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "retry", ResourceType: "webhook_outbound_delivery",
		ResourceID: delivery.ID.String(), ResourceName: delivery.EventType,
		Summary: "retried outbound webhook delivery via platform assistant",
	})
	return encodeJSON(map[string]any{"accepted": true, "delivery": webhookOutboundDeliverySummary(delivery, false)})
}
