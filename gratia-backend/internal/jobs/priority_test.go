package jobs

import "testing"

func TestDefaultPriority(t *testing.T) {
	if got := DefaultPriority(KindReindexEmbeddings); got != 10 {
		t.Fatalf("reindex priority = %d, want 10", got)
	}
	if got := DefaultPriority(KindReconcileBifrost); got != -10 {
		t.Fatalf("reconcile priority = %d, want -10", got)
	}
	if got := DefaultPriority(KindAgentRun); got != 5 {
		t.Fatalf("agent run priority = %d, want 5", got)
	}
	if got := DefaultPriority(KindIngestKnowledgeDocument); got != 0 {
		t.Fatalf("ingest priority = %d, want 0", got)
	}
}
