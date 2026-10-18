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

// EmitAgentRunStarted notifies subscribers when an async agent run is enqueued.
func EmitAgentRunStarted(ctx context.Context, runID, agentID uuid.UUID, triggerKind string) {
	data := map[string]any{
		"run_id":   runID.String(),
		"agent_id": agentID.String(),
		"status":   "pending",
	}
	if triggerKind != "" {
		data["trigger_kind"] = triggerKind
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventAgentRunStarted,
		ID:   runID.String() + ":started",
		Data: data,
	})
}

// EmitAgentRunCompleted notifies subscribers of a successful agent run.
func EmitAgentRunCompleted(ctx context.Context, q *db.Queries, run db.GratiaAgentRun, triggerKind string) {
	emitBestEffort(ctx, PlatformEvent{
		Type: EventAgentRunCompleted,
		ID:   run.ID.String(),
		Data: agentRunEventData(run, triggerKind, "completed"),
	})
}

// EmitAgentRunCompletedSync notifies subscribers for a sync agent run (playground / API)
// that did not persist a gratia.agent_runs row.
func EmitAgentRunCompletedSync(ctx context.Context, agentID, runID uuid.UUID, triggerKind string, tokensIn, tokensOut int32, durationMs int64) {
	data := map[string]any{
		"run_id":       runID.String(),
		"agent_id":     agentID.String(),
		"status":       "completed",
		"trigger_kind": triggerKind,
		"tokens_in":    tokensIn,
		"tokens_out":   tokensOut,
		"duration_ms":  durationMs,
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventAgentRunCompleted,
		ID:   runID.String(),
		Data: data,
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
	return jobqueue.EnqueueWithOpts(ctx, q, jobqueue.KindWebhookDelivery, map[string]uuid.UUID{
		"delivery_id": delivery.ID,
	}, sub.MaxAttempts, jobqueue.EnqueueOpts{DedupeKey: "webhook:" + delivery.ID.String()})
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

// EmitBackgroundJobFailed notifies subscribers when a job is exhausted into the DLQ.
func EmitBackgroundJobFailed(ctx context.Context, jobID int64, kind, errMsg, errKind string, attempts int, dlqID uuid.UUID) {
	if kind == jobqueue.KindWebhookDelivery {
		return // never recurse: a failed delivery must not emit another delivery
	}
	data := map[string]any{
		"job_id":   jobID,
		"kind":     kind,
		"error":    errMsg,
		"attempts": attempts,
	}
	if errKind != "" {
		data["error_kind"] = errKind
	}
	if dlqID != uuid.Nil {
		data["dlq_id"] = dlqID.String()
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventBackgroundJobFailed,
		ID:   fmt.Sprintf("%d:%s", jobID, kind),
		Data: data,
	})
}

// EmitScheduleTick notifies subscribers that a scheduled sync was enqueued.
func EmitScheduleTick(ctx context.Context, knowledgeID uuid.UUID, source string) {
	if knowledgeID == uuid.Nil {
		return
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventScheduleTick,
		ID:   uuid.New().String(),
		Data: map[string]any{
			"knowledge_id": knowledgeID.String(),
			"source":       source,
			"trigger":      "scheduled_sync",
		},
	})
}

// EmitSandboxDeployFinished notifies subscribers when a sandbox deploy ends.
func EmitSandboxDeployFinished(ctx context.Context, sandboxID uuid.UUID, name, status, errMsg string) {
	data := map[string]any{
		"sandbox_id": sandboxID.String(),
		"name":       name,
		"status":     status,
	}
	if errMsg != "" {
		data["error"] = errMsg
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventSandboxDeployFinished,
		ID:   uuid.New().String(),
		Data: data,
	})
}

// EmitAutoscalingScaled notifies subscribers when replicas actually change.
func EmitAutoscalingScaled(ctx context.Context, eventID int64, targetType, targetName string, previous, desired int32, reason string, dryRun bool) {
	if dryRun {
		return
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventAutoscalingScaled,
		ID:   fmt.Sprintf("as:%d", eventID),
		Data: map[string]any{
			"target_type": targetType,
			"target_name": targetName,
			"previous":    previous,
			"desired":     desired,
			"reason":      reason,
		},
	})
}

// EmitAuditRecorded notifies subscribers of an admin audit row (no detail payload).
func EmitAuditRecorded(ctx context.Context, auditID uuid.UUID, action, resourceType, resourceID, resourceName, summary string) {
	emitBestEffort(ctx, PlatformEvent{
		Type: EventAuditRecorded,
		ID:   auditID.String(),
		Data: map[string]any{
			"audit_id":      auditID.String(),
			"action":        action,
			"resource_type": resourceType,
			"resource_id":   resourceID,
			"resource_name": resourceName,
			"summary":       summary,
		},
	})
}

// EmitRbacDenied notifies opt-in SIEM subscribers of a sensitive permission denial.
func EmitRbacDenied(ctx context.Context, userID, permission, path, method, tool string) {
	id := uuid.New().String()
	data := map[string]any{
		"user_id":    userID,
		"permission": permission,
		"path":       path,
		"method":     method,
	}
	if tool != "" {
		data["tool"] = tool
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventRbacDenied,
		ID:   id,
		Data: data,
	})
}

// EmitUsageQuotaExceeded notifies subscribers when a FinOps token quota blocks a request.
func EmitUsageQuotaExceeded(ctx context.Context, subject, message, period string, used, limit, reserved int64) {
	id := uuid.New().String()
	data := map[string]any{
		"subject": subject,
		"used":    used,
		"limit":   limit,
		"period":  period,
	}
	if message != "" {
		data["message"] = message
	}
	if reserved > 0 {
		data["estimated_input"] = reserved
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventUsageQuotaExceeded,
		ID:   id,
		Data: data,
	})
}

// EmitAuthLoginFailed notifies subscribers of a failed login (no password; no raw email).
func EmitAuthLoginFailed(ctx context.Context, outcome, userID string) {
	id := uuid.New().String()
	data := map[string]any{
		"outcome": outcome,
	}
	if userID != "" {
		data["user_id"] = userID
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventAuthLoginFailed,
		ID:   id,
		Data: data,
	})
}

// EmitUserAPIKeyRotated notifies subscribers when a user API key is regenerated.
func EmitUserAPIKeyRotated(ctx context.Context, userID uuid.UUID) {
	emitBestEffort(ctx, PlatformEvent{
		Type: EventUserAPIKeyRotated,
		ID:   userID.String() + ":api_key:" + uuid.New().String(),
		Data: map[string]any{
			"user_id": userID.String(),
		},
	})
}

// EmitWebhookOutboundExhausted notifies subscribers when an outbound delivery is dead.
// Skips recursion when the exhausted delivery was itself an exhaustion event.
func EmitWebhookOutboundExhausted(ctx context.Context, deliveryID, subscriptionID uuid.UUID, eventType, errMsg string, attempts int32, httpStatus int) {
	if eventType == EventWebhookOutboundExhausted {
		return
	}
	data := map[string]any{
		"delivery_id":     deliveryID.String(),
		"subscription_id": subscriptionID.String(),
		"event_type":      eventType,
		"attempts":        attempts,
	}
	if errMsg != "" {
		data["error"] = errMsg
	}
	if httpStatus > 0 {
		data["http_status"] = httpStatus
	}
	emitBestEffort(ctx, PlatformEvent{
		Type: EventWebhookOutboundExhausted,
		ID:   deliveryID.String(),
		Data: data,
	})
}

func emitBestEffort(ctx context.Context, ev PlatformEvent) {
	if db.Pool == nil {
		return
	}
	q := db.New(db.Pool)
	if err := Emit(ctx, q, ev); err != nil {
		slog.Warn("webhooks outbound emit failed",
			"event", ev.Type,
			"event_id", ev.ID,
			"err", err,
		)
	}
}
