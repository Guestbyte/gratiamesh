package embedding

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgxpool"
)

func embeddingLLM(provider, modelName, name string) db.GratiaLLM {
	extra, _ := json.Marshal(map[string]interface{}{
		"gm": map[string]interface{}{"type": "embeddings"},
	})
	return db.GratiaLLM{
		Name:      name,
		Provider:  provider,
		ModelName: modelName,
		Enabled:   true,
		Extra:     extra,
	}
}

func openTestQueries(t *testing.T) *db.Queries {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil || pool.Ping(context.Background()) != nil {
		t.Skip("postgres unavailable")
	}
	t.Cleanup(pool.Close)
	_, err = pool.Exec(context.Background(), "INSERT INTO gratia.llm_providers (name, kind, enabled) VALUES ('openai', 'openai', true) ON CONFLICT (name) DO UPDATE SET enabled = true")
	if err != nil {
		t.Fatalf("register openai provider: %v", err)
	}
	return db.New(pool)
}

func TestBifrostModelFromLLM_nilQueriesFailsClosed(t *testing.T) {
	llm := embeddingLLM("openai", "text-embedding-3-small", "embed-small")
	if _, err := BifrostModelFromLLM(context.Background(), nil, llm); err == nil {
		t.Fatal("expected error when provider lookup is unavailable")
	}
}

func TestBifrostModelFromLLM(t *testing.T) {
	q := openTestQueries(t)
	llm := embeddingLLM("openai", "text-embedding-3-small", "embed-small")
	got, err := BifrostModelFromLLM(context.Background(), q, llm)
	if err != nil {
		t.Fatal(err)
	}
	if got != "openai/text-embedding-3-small" {
		t.Fatalf("got %q", got)
	}
}

func TestBifrostModelFromLLM_rejectsChat(t *testing.T) {
	extra, _ := json.Marshal(map[string]interface{}{"gm": map[string]interface{}{"type": "llm"}})
	_, err := BifrostModelFromLLM(context.Background(), nil, db.GratiaLLM{Name: "gpt", Provider: "openai", ModelName: "gpt-4", Enabled: true, Extra: extra})
	if err == nil {
		t.Fatal("expected error for non-embedding LLM")
	}
}

func TestBifrostModelFromLLM_disabled(t *testing.T) {
	llm := embeddingLLM("openai", "text-embedding-3-small", "off")
	llm.Enabled = false
	_, err := BifrostModelFromLLM(context.Background(), nil, llm)
	if err == nil {
		t.Fatal("expected disabled error")
	}
}

func TestStorageKeyForLLM_withDimensionSuffix(t *testing.T) {
	q := openTestQueries(t)
	llm := embeddingLLM("openai", "text-embedding-3-small/1536", "embed-dim")
	key := storageKeyForLLM(context.Background(), q, llm)
	if key != "openai/text-embedding-3-small/1536" {
		t.Fatalf("storage key = %q", key)
	}
}

func TestStorageKeyForLLM_withoutSuffix(t *testing.T) {
	q := openTestQueries(t)
	llm := embeddingLLM("openai", "text-embedding-3-small", "embed-plain")
	key := storageKeyForLLM(context.Background(), q, llm)
	if key != "openai/text-embedding-3-small" {
		t.Fatalf("storage key = %q", key)
	}
}
