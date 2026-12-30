package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestValidateProviderUpstream(t *testing.T) {
	if err := ValidateProviderUpstream("openrouter", UpstreamDirect); err != nil {
		t.Fatalf("openrouter direct: %v", err)
	}
	if err := ValidateProviderUpstream("openai", UpstreamDirect); err == nil {
		t.Fatal("expected openai direct to fail")
	}
	if err := ValidateProviderUpstream("azure", UpstreamBifrost); err != nil {
		t.Fatalf("azure bifrost: %v", err)
	}
}

func TestDirectUpstreamModelID_noDoublePrefix(t *testing.T) {
	got := directUpstreamModelID("openrouter", "openrouter/openai/gpt-4o")
	want := "openai/gpt-4o"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
	got = directUpstreamModelID("openrouter", "openai/gpt-4o")
	if got != "openai/gpt-4o" {
		t.Fatalf("got %q", got)
	}
}

func TestBifrostModelID_unchanged(t *testing.T) {
	got := BifrostModelID("openrouter", "openai/gpt-4o")
	if got != "openrouter/openai/gpt-4o" {
		t.Fatalf("got %q", got)
	}
}

// gpt-6-luna is stored as provider=openrouter, model_name=openai/gpt-6-luna.
// Bifrost needs openrouter/openai/gpt-6-luna — not openai/gpt-6-luna (direct id).
func TestBifrostModelID_openrouterNestedVendor(t *testing.T) {
	got := BifrostModelID("openrouter", "openai/gpt-6-luna")
	if got != "openrouter/openai/gpt-6-luna" {
		t.Fatalf("got %q", got)
	}
	direct := directUpstreamModelID("openrouter", "openai/gpt-6-luna")
	if direct != "openai/gpt-6-luna" {
		t.Fatalf("direct got %q", direct)
	}
	if got == direct {
		t.Fatal("Bifrost and direct ids must differ for nested openrouter models")
	}
}

func TestNormalizeUpstream(t *testing.T) {
	if normalizeUpstream("") != UpstreamBifrost {
		t.Fatal("empty should default bifrost")
	}
	if normalizeUpstream("direct") != UpstreamDirect {
		t.Fatal("direct")
	}
}

func TestCanonicalUpstream(t *testing.T) {
	got, err := CanonicalUpstream("")
	if err != nil || got != UpstreamBifrost {
		t.Fatalf("empty: %q %v", got, err)
	}
	got, err = CanonicalUpstream("DIRECT")
	if err != nil || got != UpstreamDirect {
		t.Fatalf("direct: %q %v", got, err)
	}
	if _, err := CanonicalUpstream("sidecar"); err == nil {
		t.Fatal("expected reject")
	}
}

func TestDirectGatewayChatUsesBearerAndCatalogueModel(t *testing.T) {
	var gotAuth, gotPath, gotModel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		gotModel, _ = body["model"].(string)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"ok"}}]}`)
	}))
	defer srv.Close()

	gw := NewOpenAICompatDirectGateway(srv.URL, "sk-test")
	body, err := gw.ChatCompletions(context.Background(), ChatRequest{
		Model:    "openai/gpt-4o",
		Messages: []ChatMessage{{Role: "user", Content: "ping"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	defer body.Close()
	if gotPath != "/v1/chat/completions" || gotAuth != "Bearer sk-test" || gotModel != "openai/gpt-4o" {
		t.Fatalf("path=%q auth=%q model=%q", gotPath, gotAuth, gotModel)
	}
}

func TestFindCatalogModel_keepsOpenRouterID(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			http.NotFound(w, r)
			return
		}
		_, _ = io.WriteString(w, `{"data":[{"id":"openai/gpt-4o","context_length":128000,"architecture":{"modality":"text+image->text","input_modalities":["text","image"]},"supported_parameters":["tools"]}]}`)
	}))
	defer srv.Close()
	c := NewOpenAICompatDirectGateway(srv.URL, "sk").(*BifrostClient)
	m, err := c.FindCatalogModel(context.Background(), "openai/gpt-4o")
	if err != nil {
		t.Fatal(err)
	}
	if m.ID != "openai/gpt-4o" || m.ContextLength != 128000 || len(m.InputModalities) != 2 {
		t.Fatalf("%+v", m)
	}
}

func TestResolveLLMUpstreamRoute_directStripsGratiaPrefix(t *testing.T) {
	q, ctx := setupTestDB(t)
	name := fmt.Sprintf("orx-%d", time.Now().UnixNano())
	provider, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:     name,
		Kind:     "openrouter",
		Config:   []byte("{}"),
		Enabled:  true,
		Upstream: UpstreamDirect,
		APIKey:   pgtype.Text{String: "sk-direct", Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanupProvider(t, q, provider.ID)
	llm, err := q.CreateLLM(ctx, db.CreateLLMParams{
		Name:      name + "-chat",
		Provider:  name,
		ModelName: name + "/openai/gpt-4o",
		Enabled:   true,
		Extra:     []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteLLM(context.Background(), llm.ID) })

	route, err := ResolveLLMUpstreamRoute(ctx, q, llm)
	if err != nil {
		t.Fatal(err)
	}
	if !route.Direct || route.ModelID != "openai/gpt-4o" {
		t.Fatalf("direct=%v model=%q", route.Direct, route.ModelID)
	}
	client, ok := unwrapBifrostClient(route.Gateway)
	if !ok || client.BaseURL() != "https://openrouter.ai/api" || client.APIKey() != "sk-direct" {
		t.Fatalf("base=%q key=%q", client.BaseURL(), client.APIKey())
	}
}

func TestOpenRouterDirectBase_default(t *testing.T) {
	base := openRouterDirectBase(db.GratiaLLMProvider{Kind: "openrouter", Config: []byte("{}")})
	if base != "https://openrouter.ai/api" {
		t.Fatalf("base=%q", base)
	}
}
