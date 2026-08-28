package webhooks

// Outbound platform event type names (D8).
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

// PlatformEvent is emitted when an internal platform action completes.
type PlatformEvent struct {
	Type string
	// ID is the idempotency key per subscription (e.g. run_id, index_run_id).
	ID   string
	Data map[string]any
}
