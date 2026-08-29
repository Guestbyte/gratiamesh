package webhooks

import (
	"fmt"
	"strings"
)
const (
	EventAgentRunCompleted         = "agent_run.completed"
	EventAgentRunFailed            = "agent_run.failed"
	EventKnowledgeReindexFinished  = "knowledge.reindex.finished"
	EventWebhookTest               = "webhook.test"
)

// AllOutboundEvents lists event types selectable in admin UI (excludes test-only).
var AllOutboundEvents = []string{
	EventAgentRunCompleted,
	EventAgentRunFailed,
	EventKnowledgeReindexFinished,
}

// ValidateSubscriptionEvents ensures every event is allowed for subscriptions.
func ValidateSubscriptionEvents(events []string) error {
	if len(events) == 0 {
		return fmt.Errorf("at least one event is required")
	}
	allowed := map[string]struct{}{
		EventAgentRunCompleted:        {},
		EventAgentRunFailed:           {},
		EventKnowledgeReindexFinished: {},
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
