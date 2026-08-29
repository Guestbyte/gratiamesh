package webhooks

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"gratia/internal/db"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
)

// Index run terminal statuses (mirror knowledgesvc without importing it).
const (
	IndexRunStatusCompleted = "completed"
	IndexRunStatusFailed    = "failed"
)

// EmitAgentRunCompleted notifies subscribers of a successful agent run.
func EmitAgentRunCompleted(ctx context.Context, q *db.Queries, run db.GratiaAgentRun, triggerKind string) {
	emitBestEffort(ctx, PlatformEvent{
		Type: EventAgentRunCompleted,
		ID:   run.ID.String(),
		Data: agentRunEventData(run, triggerKind, "completed"),
	})
}

// EmitAgentRunFailed notifies subscribers of a failed agent run.
func EmitAgentRunFailed(ctx context.Context, q *db.Queries, runID, agentID uuid.UUID, errMsg, triggerKind string) {
	emitBestEffort(ctx, PlatformEvent{
		Type: EventAgentRunFailed,
		ID:   runID.String(),
		Data: map[string]any{
			"run_id":       runID.String(),
			"agent_id":     agentID.String(),
			"status":       "failed",
			"error":        errMsg,
			"trigger_kind": triggerKind,
		},
	})
}

// EmitKnowledgeReindexFinished notifies subscribers when an index run completes.
func EmitKnowledgeReindexFinished(ctx context.Context, q *db.Queries, row db.GratiaKnowledgeIndexRun) {
	if row.Status != IndexRunStatusCompleted && row.Status != IndexRunStatusFailed {
		return
	}
	data := map[string]any{
		"knowledge_id": row.KnowledgeID.String(),
		"index_run_id": row.ID.String(),
		"status":       row.Status,
		"trigger":      row.Trigger,
	}
	if row.DurationSecs > 0 {
		data["duration_secs"] = row.DurationSecs
	}
	if row.ErrorText.Valid && row.ErrorText.String != "" {
		data["error"] = row.ErrorText.String
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventKnowledgeReindexFinished,
		ID:   row.ID.String(),
		Data: data,
	})
}

// EmitSubscriptionTest enqueues a webhook.test delivery for one subscription.
func EmitSubscriptionTest(ctx context.Context, q *db.Queries, subscriptionID uuid.UUID) error {
	sub, err := q.GetWebhookSubscriptionByID(ctx, subscriptionID)
	if err != nil {
		return fmt.Errorf("webhooks: test subscription: %w", err)
	}
	if !sub.Enabled {
		return fmt.Errorf("webhooks: subscription disabled")
	}
	eventID := uuid.New().String()
	data := map[string]any{
		"ping":            true,
		"subscription_id": subscriptionID.String(),
	}
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	delivery, err := q.InsertWebhookOutboundDelivery(ctx, db.InsertWebhookOutboundDeliveryParams{
		SubscriptionID: subscriptionID,
		EventType:      EventWebhookTest,
		EventID:        eventID,
		Payload:        payload,
	})
	if err != nil {
		return fmt.Errorf("webhooks: insert test delivery: %w", err)
	}
	return jobqueue.Enqueue(ctx, q, jobqueue.KindWebhookDelivery, map[string]uuid.UUID{
		"delivery_id": delivery.ID,
	}, sub.MaxAttempts)
}

func agentRunEventData(run db.GratiaAgentRun, triggerKind, status string) map[string]any {
	data := map[string]any{
		"run_id":       run.ID.String(),
		"agent_id":     run.AgentID.String(),
		"status":       status,
		"trigger_kind": triggerKind,
	}
	if run.TokensIn.Valid {
		data["tokens_in"] = run.TokensIn.Int32
	}
	if run.TokensOut.Valid {
		data["tokens_out"] = run.TokensOut.Int32
	}
	if run.StartedAt.Valid && run.CompletedAt.Valid {
		ms := run.CompletedAt.Time.Sub(run.StartedAt.Time).Milliseconds()
		if ms < 0 {
			ms = 0
		}
		data["duration_ms"] = ms
	}
	if run.Error.Valid && run.Error.String != "" {
		data["error"] = run.Error.String
	}
	return data
}

func emitBestEffort(ctx context.Context, ev PlatformEvent) {
	q := db.New(db.Pool)
	if err := Emit(ctx, q, ev); err != nil {
		slog.Warn("webhooks outbound emit failed",
			"event", ev.Type,
			"event_id", ev.ID,
			"err", err,
		)
	}
}
