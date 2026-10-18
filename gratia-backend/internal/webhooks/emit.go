package webhooks

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
)

// Emit matches enabled subscriptions for a platform event, creates outbound
// delivery rows (idempotent per subscription), and enqueues WebhookDeliveryJob.
// It must not block on HTTP; callers may invoke from hot paths after run completion.
func Emit(ctx context.Context, q *db.Queries, ev PlatformEvent) error {
	ev.Type = strings.TrimSpace(ev.Type)
	ev.ID = strings.TrimSpace(ev.ID)
	if ev.Type == "" || ev.ID == "" {
		return fmt.Errorf("webhooks: emit: event type and id required")
	}
	if ev.Data == nil {
		ev.Data = map[string]any{}
	}

	subs, err := q.ListEnabledWebhookSubscriptionsByEvent(ctx, ev.Type)
	if err != nil {
		return fmt.Errorf("webhooks: list subscriptions: %w", err)
	}
	if len(subs) == 0 {
		return nil
	}

	payload, err := json.Marshal(ev.Data)
	if err != nil {
		return fmt.Errorf("webhooks: marshal event data: %w", err)
	}

	for _, sub := range subs {
		if !MatchSubscriptionFilters(sub.Filters, ev.Data) {
			continue
		}
		delivery, derr := q.InsertWebhookOutboundDelivery(ctx, db.InsertWebhookOutboundDeliveryParams{
			SubscriptionID: sub.ID,
			EventType:      ev.Type,
			EventID:        ev.ID,
			Payload:        payload,
		})
		if derr != nil {
			return fmt.Errorf("webhooks: insert outbound delivery: %w", derr)
		}
		switch delivery.Status {
		case "succeeded", "dead", "delivering":
			continue
		}
		if err := jobqueue.EnqueueWithOpts(ctx, q, jobqueue.KindWebhookDelivery, map[string]uuid.UUID{
			"delivery_id": delivery.ID,
		}, sub.MaxAttempts, jobqueue.EnqueueOpts{DedupeKey: "webhook:" + delivery.ID.String()}); err != nil {
			return fmt.Errorf("webhooks: enqueue delivery job: %w", err)
		}
	}
	return nil
}
