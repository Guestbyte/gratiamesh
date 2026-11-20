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

func TestRecordKnowledgeDocsCitationsTopByScore(t *testing.T) {
	ctx, trace := WithRunTrace(context.Background())
	docs := []*schema.Document{
		{ID: "c1", Content: "alpha passage", MetaData: map[string]any{"knowledge_id": "k1", "vector_score": 0.6, "file_name": "a.md"}},
		{ID: "c2", Content: "beta passage", MetaData: map[string]any{"knowledge_id": "k1", "vector_score": 0.9, "source_uri": "https://example.com/b"}},
		{ID: "c3", Content: "gamma", MetaData: map[string]any{"knowledge_id": "k1", "vector_score": 0.7}},
	}
	RecordKnowledgeDocs(ctx, docs, KnowledgeViaPreinject, MinVectorScorePreinject)
	cites := trace.CitationsCopy()
	if len(cites) != 3 {
		t.Fatalf("citations=%d want 3", len(cites))
	}
	if cites[0].ChunkID != "c2" || cites[0].SourceURI == "" {
		t.Fatalf("top citation=%+v want c2 with uri", cites[0])
	}
	if cites[0].Snippet != "beta passage" {
		t.Fatalf("snippet=%q", cites[0].Snippet)
	}
}

func TestRecordCitationHitWeb(t *testing.T) {
	_, trace := WithRunTrace(context.Background())
	trace.RecordCitationHit(CitationHit{
		SourceURI: "https://example.com/a",
		FileName:  "Example",
		Snippet:   "hello web",
		Score:     0.9,
		Via:       "web",
	})
	cites := trace.CitationsCopy()
	if len(cites) != 1 || cites[0].Via != "web" || cites[0].ChunkID != "https://example.com/a" {
		t.Fatalf("got %#v", cites)
	}
}
