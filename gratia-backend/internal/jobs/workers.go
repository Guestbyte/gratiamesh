// Package jobs wires the background job runner used by GratiaMesh.
//
// workers.go owns ONLY the shared building blocks: the Job struct that
// transports a unit of work, the job-kind identifiers used by Enqueue
// callers and the runner, the error classifier feeding the DLQ, and the
// ErrPermanent sentinel used by workers to flag non-retryable failures.
//
// Each concrete worker lives in its own worker_*.go file:
//   - worker_ingest.go       — knowledge document ingest pipeline
//   - worker_agent_run.go    — placeholder for async agent runs
//   - worker_eval_run.go     — eval suite runs (agent + judges)
//   - worker_prompt_improve.go — eval-driven prompt auto-improve
//   - worker_reconcile.go    — Bifrost providers + LLMs reconciliation
//   - worker_reindex.go      — embeddings reindex after model change
//
// The DLQ wrapper lives in dlq_middleware.go.
package jobs

import (
	"errors"
	"strings"
)

// Job kinds recognised by the runner. New worker types must add a new
// constant here AND a case in runner.go's processOne switch.
const (
	KindIngestKnowledge            = "IngestKnowledgeJob"
	KindIngestKnowledgeDocument    = "IngestKnowledgeDocumentJob"
	KindSyncKnowledgeS3            = "SyncKnowledgeS3Job"
	KindSyncKnowledgeDrive         = "SyncKnowledgeDriveJob"
	KindSyncKnowledgeGit           = "SyncKnowledgeGitJob"
	KindSyncKnowledgeWeb           = "SyncKnowledgeWebJob"
	KindSyncKnowledgeRSS           = "SyncKnowledgeRSSJob"
	KindSyncKnowledgeMicrosoft365  = "SyncKnowledgeMicrosoft365Job"
	KindSyncKnowledgeAzureBlob     = "SyncKnowledgeAzureBlobJob"
	KindSyncKnowledgeSFTP          = "SyncKnowledgeSFTPJob"
	KindAgentRun                   = "AgentRunJob"
	KindResumeHITL                 = "ResumeHITLJob"
	KindReconcileBifrost           = "ReconcileBifrostJob"
	KindReindexEmbeddings          = "ReindexEmbeddingsJob"
	KindReindexKnowledge           = "ReindexKnowledgeJob"
	KindGraphMutation              = "GraphMutationJob"
	KindExtractEntities            = "ExtractEntitiesJob"
	KindReembedGraphEntities       = "ReembedGraphEntitiesJob"
	KindDiscoverKnowledge          = "DiscoverKnowledgeJob"
	KindAutoscaleReconcile         = "AutoscaleReconcileJob"
	KindExportConfig               = "ExportConfigJob"
	KindWebhookDelivery            = "WebhookDeliveryJob"
	KindEvalRun                    = "EvalRunJob"
	KindPromptImprove              = "PromptImproveJob"
	KindQualityCheck               = "QualityCheckJob"
	KindAgentMemorySync            = "AgentMemorySyncJob"
	KindRebuildHNSW                = "RebuildHNSWIndexJob"
	KindReconcileObjects           = "ReconcileObjectStorageJob"
	KindKnowledgeEmbeddingSnapshot = "KnowledgeEmbeddingSnapshotJob"
	KindKnowledgeEmbeddingRestore  = "KnowledgeEmbeddingRestoreJob"
	KindSandboxHelperInvoke        = "SandboxHelperInvokeJob"
	KindMaterializeRecords         = "MaterializeRecordsJob"
)

// ErrPermanent marks an error as non-retryable. Wrap with %w so callers can
// distinguish "this will never succeed" from "try again later".
var ErrPermanent = errors.New("permanent error")

// Job is the dequeued unit of work passed to every worker. It is a runtime
// projection of gratia.background_jobs row, not the row itself, so workers
// don't depend on the sqlc schema.
type Job struct {
	ID          int64
	Args        []byte
	Attempts    int
	MaxAttempts int
	Kind        string
}

// classifyError turns a worker error into one of the DLQ error_kind tags.
// The substrings are matched on the formatted message so wrapped errors
// (fmt.Errorf("...: %w", err)) still classify correctly.
func classifyError(err error) string {
	if err == nil {
		return ""
	}
	s := err.Error()
	switch {
	case strings.Contains(s, "unsupported") || strings.Contains(s, "corrupted"):
		return "permanent_unsupported"
	case strings.Contains(s, "timeout"):
		return "transient_timeout"
	case strings.Contains(s, "connection refused") || strings.Contains(s, "ECONNREFUSED"):
		return "transient_connection"
	case strings.Contains(s, "429") || strings.Contains(s, "rate limit"):
		return "transient_rate_limit"
	case strings.Contains(s, "402") || strings.Contains(s, "payment required") || strings.Contains(s, "credit"):
		return "permanent_quota"
	case strings.Contains(s, "5") && len(s) < 10:
		return "transient_5xx"
	default:
		return "unknown"
	}
}
