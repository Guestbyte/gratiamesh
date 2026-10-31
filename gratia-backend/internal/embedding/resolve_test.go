package embedding

import (
	"context"
	"encoding/json"
	"testing"

	"gratia/internal/db"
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

func TestBifrostModelFromLLM(t *testing.T) {
	llm := embeddingLLM("openai", "text-embedding-3-small", "embed-small")
	got, err := BifrostModelFromLLM(context.Background(), nil, llm)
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
	llm := embeddingLLM("openai", "text-embedding-3-small/1536", "embed-dim")
	key := storageKeyForLLM(context.Background(), nil, llm)
	if key != "openai/text-embedding-3-small/1536" {
		t.Fatalf("storage key = %q", key)
	}
}

func TestStorageKeyForLLM_withoutSuffix(t *testing.T) {
	llm := embeddingLLM("openai", "text-embedding-3-small", "embed-plain")
	key := storageKeyForLLM(context.Background(), nil, llm)
	if key != "openai/text-embedding-3-small" {
		t.Fatalf("storage key = %q", key)
	}
}
