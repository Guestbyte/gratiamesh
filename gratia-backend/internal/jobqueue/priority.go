package jobqueue

const (
	KindIngestKnowledge         = "IngestKnowledgeJob"
	KindIngestKnowledgeDocument = "IngestKnowledgeDocumentJob"
	KindSyncKnowledgeS3         = "SyncKnowledgeS3Job"
	KindSyncKnowledgeDrive      = "SyncKnowledgeDriveJob"
	KindSyncKnowledgeGit        = "SyncKnowledgeGitJob"
	KindSyncKnowledgeWeb        = "SyncKnowledgeWebJob"
	KindAgentRun                = "AgentRunJob"
	KindReconcileBifrost        = "ReconcileBifrostJob"
	KindReindexEmbeddings       = "ReindexEmbeddingsJob"
	KindReindexKnowledge        = "ReindexKnowledgeJob"
	KindWebhookDelivery         = "WebhookDeliveryJob"
)

// DefaultPriority returns enqueue priority for a job kind.
func DefaultPriority(kind string) int16 {
	switch kind {
	case KindReindexEmbeddings:
		return 10
	case KindReindexKnowledge:
		return 10
	case KindAgentRun:
		return 5
	case KindWebhookDelivery:
		return 5
	case KindReconcileBifrost:
		return -10
	case "AutoscaleReconcileJob":
		return -5
	default:
		return 0
	}
}
