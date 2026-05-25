package handlers

import (
	"encoding/json"
	"testing"
)

func TestCreateKnowledgeCollectionRequest_json(t *testing.T) {
	raw := `{"name":"docs","source_type":"files","embedding_llm_id":"550e8400-e29b-41d4-a716-446655440000"}`
	var req CreateKnowledgeCollectionRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	if req.Name != "docs" || req.EmbeddingLLMID == "" {
		t.Fatalf("unexpected decode: %+v", req)
	}
}

func TestBuildLLMExtraJSON_embeddingType(t *testing.T) {
	b, err := buildLLMExtraJSON(LLMRequest{
		Name:      "embed-1",
		Type:      "embeddings",
		Provider:  "openai",
		ModelName: "text-embedding-3-small",
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if llmTypeFromExtraJSON(b) != llmTypeEmbedding {
		t.Fatalf("extra type = %q", llmTypeFromExtraJSON(b))
	}
}

func TestListLLMs_typeFilter(t *testing.T) {
	chatExtra, _ := json.Marshal(map[string]interface{}{"sofia": map[string]interface{}{"type": "llm"}})
	embExtra, _ := json.Marshal(map[string]interface{}{"sofia": map[string]interface{}{"type": "embeddings"}})
	if llmTypeFromExtraJSON(chatExtra) != "llm" || llmTypeFromExtraJSON(embExtra) != llmTypeEmbedding {
		t.Fatal("type detection")
	}
}
