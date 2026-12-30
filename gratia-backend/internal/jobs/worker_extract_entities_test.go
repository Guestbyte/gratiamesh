package jobs

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/slugutil"
	"gratia/internal/textgraphsvc"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type stubExtractLLM struct {
	content string
}

func (s stubExtractLLM) Complete(_ context.Context, _ textgraphsvc.CompletionRequest) (textgraphsvc.CompletionResponse, error) {
	return textgraphsvc.CompletionResponse{Content: s.content, TokensIn: 10, TokensOut: 20}, nil
}

func TestExtractEntitiesWorker_enqueuesMutation(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		t.Skipf("ping: %v", err)
	}
	defer pool.Close()
	db.Pool = pool
	q := db.New(pool)
	ctx := context.Background()

	name := "extract-worker-" + uuid.New().String()[:8]
	k, err := q.CreateGraphKnowledgeCollection(ctx, db.CreateGraphKnowledgeCollectionParams{
		Name:        name,
		Slug:        slugutil.FromName(name, "knowledge"),
		GraphConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _, _ = q.DeleteKnowledge(ctx, k.ID) }()

	chunk, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: k.ID,
		Ord:         0,
		Content:     "Alice works at Acme Corp.",
		CharCount:   25,
	})
	if err != nil {
		t.Fatal(err)
	}

	llmID := uuid.New()
	_, _ = pool.Exec(ctx, "INSERT INTO gratia.llm_providers (name, kind, enabled) VALUES ('testprov', 'openai', true) ON CONFLICT (name) DO UPDATE SET enabled = true")
	_, _ = pool.Exec(ctx, "INSERT INTO gratia.llms (id, name, provider, model_name, enabled) VALUES ($1, $2, 'testprov', 'test-model', true)", llmID, "extract-test-"+llmID.String()[:8])
	defer func() { _, _ = pool.Exec(ctx, "DELETE FROM gratia.llms WHERE id = $1", llmID) }()

	w := &extractEntitiesWorker{
		q: q,
		load: func(_ context.Context, graphKnowledgeID, sourceKnowledgeID, chunkID uuid.UUID) (string, string, string, string, string, []string, []string, error) {
			return "Alice works at Acme Corp.", "TestGraph", "", "", llmID.String(), nil, nil, nil
		},
		llm: func() textgraphsvc.LLMClient {
			return stubExtractLLM{content: `{"entities":[{"name":"Alice","label":"Person","properties":{}}],"relationships":[]}`}
		},
	}

	args, _ := json.Marshal(ExtractEntitiesJobArgs{
		GraphKnowledgeID:  k.ID,
		SourceKnowledgeID: k.ID,
		ChunkID:           chunk.ID,
	})
	if err := w.Work(ctx, &Job{ID: 1, Args: args}); err != nil {
		t.Fatalf("Work: %v", err)
	}

	muts, err := q.ListGraphMutations(ctx, db.ListGraphMutationsParams{KnowledgeID: k.ID, Limit: 10, Offset: 0})
	if err != nil {
		t.Fatal(err)
	}
	if len(muts) == 0 {
		t.Fatal("expected pending mutation from EnqueueExtraction")
	}
}
