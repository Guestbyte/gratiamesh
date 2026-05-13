package llmgateway

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type testCache struct {
	data map[string][]Model
}

func (t *testCache) Get(key string) ([]Model, bool) {
	val, ok := t.data[key]
	return val, ok
}

func (t *testCache) Set(key string, models []Model, ttl time.Duration) {
	t.data[key] = models
}

func (t *testCache) Invalidate(key string) {
	delete(t.data, key)
}

func TestListModels(t *testing.T) {
	expected := []Model{
		{ID: "gpt-4", Object: "model", Created: 1687882411, OwnedBy: "openai"},
		{ID: "gpt-3.5-turbo", Object: "model", Created: 1677649963, OwnedBy: "openai"},
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/v1/models" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": expected,
		})
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL).(*BifrostClient)
	models, err := client.ListModels(context.Background())
	if err != nil {
		t.Fatalf("list models: %v", err)
	}
	if len(models) != len(expected) {
		t.Fatalf("expected %d models, got %d", len(expected), len(models))
	}
	if models[0].ID != "gpt-4" {
		t.Fatalf("expected gpt-4, got %s", models[0].ID)
	}
}

func TestListModelsWithCache(t *testing.T) {
	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": []Model{{ID: "gpt-4", Object: "model", Created: 1, OwnedBy: "openai"}},
		})
	}))
	defer server.Close()

	cache := &testCache{data: make(map[string][]Model)}
	client := NewBifrostClientWithHTTP(server.URL, server.Client()).(*BifrostClient)
	client = client.withCache(cache)

	ctx := context.Background()

	_, _ = client.ListModels(ctx)
	_, _ = client.ListModels(ctx)

	if callCount != 1 {
		t.Fatalf("expected 1 call (cached), got %d", callCount)
	}
}

func TestEnsureProvider(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/providers" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		var spec ProviderSpec
		if err := json.NewDecoder(r.Body).Decode(&spec); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		if spec.Name != "openai" {
			t.Fatalf("expected name openai, got %s", spec.Name)
		}
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL)
	err := client.EnsureProvider(context.Background(), ProviderSpec{
		Name: "openai",
		Kind: "openai",
		Config: map[string]interface{}{"api_key": "test"},
	})
	if err != nil {
		t.Fatalf("ensure provider: %v", err)
	}
}

func TestChatCompletions(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/chat/completions" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"id": "chatcmpl-test",
			"choices": []map[string]interface{}{
				{"message": map[string]string{"role": "assistant", "content": "Hello"}},
			},
		})
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL)
	reader, err := client.ChatCompletions(context.Background(), ChatRequest{
		Model: "gpt-4",
		Messages: []ChatMessage{
			{Role: "user", Content: "Hi"},
		},
	})
	if err != nil {
		t.Fatalf("chat completions: %v", err)
	}
	defer reader.Close()

	var result map[string]interface{}
	if err := json.NewDecoder(reader).Decode(&result); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if result["id"] != "chatcmpl-test" {
		t.Fatalf("expected chatcmpl-test, got %v", result["id"])
	}
}

func TestUsage(t *testing.T) {
	now := time.Now()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/usage" {
			t.Fatalf("unexpected request: %s %s", r.Method, r.URL.Path)
		}
		_ = json.NewEncoder(w).Encode(UsageReport{
			TotalRequests: 100,
			TotalTokens:   5000,
			Period:        now,
		})
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL)
	report, err := client.Usage(context.Background(), now.Add(-24*time.Hour))
	if err != nil {
		t.Fatalf("usage: %v", err)
	}
	if report.TotalRequests != 100 {
		t.Fatalf("expected 100 requests, got %d", report.TotalRequests)
	}
	if report.TotalTokens != 5000 {
		t.Fatalf("expected 5000 tokens, got %d", report.TotalTokens)
	}
}

func TestRetryOnFailure(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 2 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]interface{}{
			"data": []Model{{ID: "gpt-4", Object: "model"}},
		})
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL)
	_, err := client.ListModels(context.Background())
	if err == nil {
		t.Fatalf("expected error on 503 without retry")
	}
}
