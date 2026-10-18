package webhooks

import (
	"fmt"
	"strings"
)

const (
	EventAgentRunCompleted        = "agent_run.completed"
	EventAgentRunFailed           = "agent_run.failed"
	EventAgentRunStarted          = "agent_run.started"
	EventKnowledgeReindexFinished = "knowledge.reindex.finished"
	EventBackgroundJobFailed      = "background_job.failed"
	EventScheduleTick             = "schedule.tick"
	EventSandboxDeployFinished    = "sandbox.deploy.finished"
	EventAutoscalingScaled        = "autoscaling.scaled"
	EventAuditRecorded            = "audit.recorded"
	EventRbacDenied               = "rbac.denied"
	EventUsageQuotaExceeded       = "usage.quota.exceeded"
	EventAuthLoginFailed          = "auth.login.failed"
	EventUserAPIKeyRotated        = "user.api_key.rotated"
	EventWebhookOutboundExhausted = "webhook.outbound.exhausted"
	EventWebhookTest              = "webhook.test"
)

// AllOutboundEvents lists event types selectable in admin UI (excludes test-only).
var AllOutboundEvents = []string{
	EventAgentRunCompleted,
	EventAgentRunFailed,
	EventAgentRunStarted,
	EventKnowledgeReindexFinished,
	EventBackgroundJobFailed,
	EventScheduleTick,
	EventSandboxDeployFinished,
	EventAutoscalingScaled,
	EventAuditRecorded,
	EventRbacDenied,
	EventUsageQuotaExceeded,
	EventAuthLoginFailed,
	EventUserAPIKeyRotated,
	EventWebhookOutboundExhausted,
}

// ValidateSubscriptionEvents ensures every event is allowed for subscriptions.
func ValidateSubscriptionEvents(events []string) error {
	if len(events) == 0 {
		return fmt.Errorf("at least one event is required")
	}
	allowed := make(map[string]struct{}, len(AllOutboundEvents))
	for _, e := range AllOutboundEvents {
		allowed[e] = struct{}{}
	}
	var n int
	for _, e := range events {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		n++
		if _, ok := allowed[e]; !ok {
			return fmt.Errorf("unsupported event %q", e)
		}
	}
	if n == 0 {
		return fmt.Errorf("at least one event is required")
	}
	return nil
}

// PlatformEvent is emitted when an internal platform action completes.
type PlatformEvent struct {
	Type string
	// ID is the idempotency key per subscription (e.g. run_id, index_run_id).
	ID   string
	Data map[string]any
}
