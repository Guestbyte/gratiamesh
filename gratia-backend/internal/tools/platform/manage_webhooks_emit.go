package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

func actionEmitWebhookEvent(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		EventType      string         `json:"event_type"`
		EventID        string         `json:"event_id"`
		Data           map[string]any `json:"data"`
		SubscriptionID string         `json:"subscription_id"`
		Name           string         `json:"name"`
		Confirm        bool           `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "webhooks.emit"); err != nil {
		return "", err
	}
	eventType := strings.TrimSpace(params.EventType)
	if eventType == "" {
		return "", fmt.Errorf("event_type is required")
	}
	if err := validateEmitEventType(eventType); err != nil {
		return "", err
	}
	// Targeted ping: subscription_id|name + webhook.test → EmitSubscriptionTest.
	if (strings.TrimSpace(params.SubscriptionID) != "" || strings.TrimSpace(params.Name) != "") &&
		eventType == webhooks.EventWebhookTest {
		sub, err := resolveWebhookSubscription(ctx, queries, params.SubscriptionID, params.Name)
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
			Action: "emit", ResourceType: "webhook_subscription",
			ResourceID: sub.ID.String(), ResourceName: sub.Name,
			Summary: "emitted webhook.test via platform assistant",
		})
		return encodeJSON(map[string]any{
			"emitted": true, "event_type": eventType, "subscription_id": sub.ID.String(), "mode": "subscription_test",
		})
	}
	eventID := strings.TrimSpace(params.EventID)
	if eventID == "" {
		eventID = uuid.New().String()
	}
	data := params.Data
	if data == nil {
		data = map[string]any{}
	}
	data["source"] = "platform_assistant"
	if err := webhooks.Emit(ctx, queries, webhooks.PlatformEvent{
		Type: eventType, ID: eventID, Data: data,
	}); err != nil {
		return "", err
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "emit", ResourceType: "webhook_event",
		ResourceID: eventID, ResourceName: eventType,
		Summary: "emitted outbound platform event via platform assistant",
	})
	return encodeJSON(map[string]any{
		"emitted": true, "event_type": eventType, "event_id": eventID, "mode": "fanout",
	})
}

func validateEmitEventType(eventType string) error {
	if eventType == webhooks.EventWebhookTest {
		return nil
	}
	for _, e := range webhooks.AllOutboundEvents {
		if e == eventType {
			return nil
		}
	}
	return fmt.Errorf("unsupported event_type %q (use gm_list_webhook_events)", eventType)
}
