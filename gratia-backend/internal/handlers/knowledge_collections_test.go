package handlers

import (
	"encoding/json"
	"testing"
)

func TestCreateKnowledgeCollectionRequest_graph_json(t *testing.T) {
	raw := `{"name":"org-chart","source_type":"graph","graph_config":{"schema_hint":"Person reports to Person"}}`
	var req CreateKnowledgeCollectionRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	if req.SourceType != "graph" || req.EmbeddingLLMID != "" {
		t.Fatalf("unexpected decode: %+v", req)
	}
}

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

func TestNormalizeCreateExtractionMode(t *testing.T) {
	cases := []struct {
		source, mode, want string
		wantErr            bool
	}{
		{"files", "", "auto", false},
		{"s3", "", "auto", false},
		{"graph", "", "inherit", false},
		{"files", "auto", "auto", false},
		{"files", "tika", "tika", false},
		{"files", "internal", "internal", false},
		{"files", "inherit", "inherit", false},
		{"files", "bogus", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeCreateExtractionMode(tc.source, tc.mode)
		if tc.wantErr {
			if err == nil {
				t.Fatalf("source=%s mode=%q: expected error", tc.source, tc.mode)
			}
			continue
		}
		if err != nil {
			t.Fatalf("source=%s mode=%q: %v", tc.source, tc.mode, err)
		}
		if got != tc.want {
			t.Fatalf("source=%s mode=%q: got %q want %q", tc.source, tc.mode, got, tc.want)
		}
	}
}

func TestCreateKnowledgeCollectionRequest_s3Platform_json(t *testing.T) {
	raw := `{
		"name":"s3-docs",
		"source_type":"s3",
		"embedding_llm_id":"550e8400-e29b-41d4-a716-446655440000",
		"s3_connection_mode":"platform",
		"s3_prefix":"knowledge/acme/",
		"sync_schedule":"1h"
	}`
	var req CreateKnowledgeCollectionRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	if req.SourceType != "s3" || req.S3ConnectionMode != "platform" {
		t.Fatalf("unexpected decode: %+v", req)
	}
	if req.S3Prefix != "knowledge/acme/" || req.SyncSchedule != "1h" {
		t.Fatalf("s3 fields: %+v", req)
	}
}

func TestUpdateKnowledgeRequest_json(t *testing.T) {
	raw := `{"name":"docs","description":"x","embedding_llm_id":"550e8400-e29b-41d4-a716-446655440000"}`
	var req UpdateKnowledgeRequest
	if err := json.Unmarshal([]byte(raw), &req); err != nil {
		t.Fatal(err)
	}
	if req.Name != "docs" || req.Description != "x" || req.EmbeddingLLMID == "" {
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
