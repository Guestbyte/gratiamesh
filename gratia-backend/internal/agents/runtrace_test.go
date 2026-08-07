package agents

import (
	"context"
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestRecordKnowledgeDocsFiltersWeakScores(t *testing.T) {
	ctx, trace := WithRunTrace(context.Background())
	docs := []*schema.Document{
		{MetaData: map[string]any{"knowledge_id": "k-strong", "vector_score": 0.72}},
		{MetaData: map[string]any{"knowledge_id": "k-weak", "vector_score": 0.22}},
		{MetaData: map[string]any{"knowledge_id": "k-strong", "vector_score": 0.81}},
		{MetaData: map[string]any{"knowledge_id": "k-border", "vector_score": 0.49}},
	}
	RecordKnowledgeDocs(ctx, docs, KnowledgeViaPreinject, MinVectorScorePreinject)
	hits := trace.KnowledgeHitsCopy()
	if len(hits) != 1 {
		t.Fatalf("hits=%d want 1 (only strong); got %+v", len(hits), hits)
	}
	if hits[0].ID != "k-strong" || hits[0].Chunks != 2 || hits[0].BestScore < 0.80 {
		t.Fatalf("unexpected hit: %+v", hits[0])
	}
}

func TestRecordKnowledgeDocsToolThreshold(t *testing.T) {
	ctx, trace := WithRunTrace(context.Background())
	docs := []*schema.Document{
		{MetaData: map[string]any{"knowledge_id": "k1", "vector_score": 0.40}},
	}
	RecordKnowledgeDocs(ctx, docs, KnowledgeViaTool, MinVectorScoreTool)
	if len(trace.KnowledgeHitsCopy()) != 1 {
		t.Fatal("expected tool hit at 0.40")
	}
}

func TestRecordKnowledgeDocsEmptyWithoutTrace(t *testing.T) {
	RecordKnowledgeDocs(context.Background(), []*schema.Document{
		{MetaData: map[string]any{"knowledge_id": "k1", "vector_score": 0.9}},
	}, KnowledgeViaTool, MinVectorScoreTool)
}
