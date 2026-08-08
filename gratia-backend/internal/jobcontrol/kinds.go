package jobcontrol

// KindMeta describes a background job kind for admin UI and docs.
type KindMeta struct {
	Kind        string `json:"kind"`
	Description string `json:"description"`
}

// KnownKinds is the canonical list of job kinds GratiaMesh may enqueue.
var KnownKinds = []KindMeta{
	{Kind: "IngestKnowledgeJob", Description: "Full knowledge ingest pipeline (legacy batch)"},
	{Kind: "IngestKnowledgeDocumentJob", Description: "Tika extract + chunk one document"},
	{Kind: "SyncKnowledgeS3Job", Description: "S3 list, enqueue ingests, tombstone, finalize"},
	{Kind: "SyncKnowledgeDriveJob", Description: "Google Drive sync phases"},
	{Kind: "SyncKnowledgeGitJob", Description: "Git repo sync phases"},
	{Kind: "SyncKnowledgeWebJob", Description: "Web crawl list, enqueue, tombstone, finalize"},
	{Kind: "AgentRunJob", Description: "Async agent graph execution"},
	{Kind: "ReconcileBifrostJob", Description: "Mirror LLM providers and API keys into Bifrost gateway"},
	{Kind: "ReindexEmbeddingsJob", Description: "Rebuild chunk embeddings for a collection"},
	{Kind: "ReindexKnowledgeJob", Description: "Rebuild chunks and embeddings for a collection"},
}
