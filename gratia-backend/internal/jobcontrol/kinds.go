package jobcontrol

// KindMeta describes a background job kind for admin UI and docs.
type KindMeta struct {
	Kind        string `json:"kind"`
	Description string `json:"description"`
}

// KnownKinds is the canonical list of job kinds GratiaMesh may enqueue.
var KnownKinds = []KindMeta{
	{Kind: "IngestKnowledgeJob", Description: "Full knowledge ingest pipeline (legacy batch)"},
	{Kind: "IngestKnowledgeDocumentJob", Description: "Tika/internal extract + chunk + embed one document"},
	{Kind: "SyncKnowledgeS3Job", Description: "S3 list, enqueue ingests, tombstone, finalize"},
	{Kind: "SyncKnowledgeDriveJob", Description: "Google Drive sync phases"},
	{Kind: "SyncKnowledgeGitJob", Description: "Git repo sync phases"},
	{Kind: "SyncKnowledgeWebJob", Description: "Web crawl list, enqueue, tombstone, finalize"},
	{Kind: "SyncKnowledgeRSSJob", Description: "RSS/Atom feed fetch, upsert entries, enqueue ingest"},
	{Kind: "SyncKnowledgeMicrosoft365Job", Description: "SharePoint list/download, enqueue ingest"},
	{Kind: "AgentRunJob", Description: "Async agent graph execution"},
	{Kind: "ReconcileBifrostJob", Description: "Mirror LLM providers and API keys into Bifrost gateway"},
	{Kind: "ReindexEmbeddingsJob", Description: "Rebuild chunk embeddings for a collection"},
	{Kind: "ReindexKnowledgeJob", Description: "Rebuild chunks and embeddings for a collection"},
	{Kind: "GraphMutationJob", Description: "Apply queued graph node/edge mutations"},
	{Kind: "ExtractEntitiesJob", Description: "LLM entity extraction from one chunk"},
	{Kind: "ReembedGraphEntitiesJob", Description: "Re-embed all graph nodes for a collection"},
	{Kind: "DiscoverKnowledgeJob", Description: "Data Intelligence L0+L1 scan (PII, glossary, DP candidates)"},
	{Kind: "MaterializeRecordsJob", Description: "Extract/upsert data product records from knowledge documents"},
	{Kind: "AutoscaleReconcileJob", Description: "Internal autoscaler: analyze queue/resources and scale Deployments"},
	{Kind: "ExportConfigJob", Description: "Build config definition bundle and store under exports/ prefix"},
	{Kind: "WebhookDeliveryJob", Description: "Signed outbound webhook HTTP delivery"},
	{Kind: "EvalRunJob", Description: "Execute eval suite: agentrun per case + judges + summary"},
	{Kind: "PromptImproveJob", Description: "Eval-driven system prompt auto-improve cycles (no agent mutation)"},
	{Kind: "KnowledgeEmbeddingSnapshotJob", Description: "Write a Parquet embedding snapshot for one knowledge collection"},
	{Kind: "KnowledgeEmbeddingRestoreJob", Description: "Restore chunk embeddings from a Parquet snapshot (no re-embed)"},
}
