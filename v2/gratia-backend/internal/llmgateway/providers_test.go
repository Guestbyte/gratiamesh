package llmgateway

import (
	"encoding/json"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func TestBifrostProviderName(t *testing.T) {
	tests := []struct {
		in, want string
	}{
		{"google", "gemini"},
		{"Google", "gemini"},
		{"gemini", "gemini"},
		{"openai", "openai"},
		{"", ""},
	}
	for _, tc := range tests {
		if got := BifrostProviderName(tc.in); got != tc.want {
			t.Fatalf("BifrostProviderName(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestBifrostModelID_googleAlias(t *testing.T) {
	got := BifrostModelID("google", "gemini-embedding-2-preview")
	want := "gemini/gemini-embedding-2-preview"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestProviderSpecFromLLM_skipsSofiaMetadata(t *testing.T) {
	extra, err := json.Marshal(map[string]interface{}{
		"sofia": map[string]interface{}{"type": "embeddings"},
	})
	if err != nil {
		t.Fatal(err)
	}
	spec := providerSpecFromLLM(db.GratiaLLM{
		Provider: "google",
		Extra:    extra,
	})
	if spec.Provider != "gemini" {
		t.Fatalf("provider = %q, want gemini", spec.Provider)
	}
	if spec.NetworkConfig != nil {
		if _, ok := spec.NetworkConfig["sofia"]; ok {
			t.Fatalf("sofia metadata must not be sent to Bifrost network_config")
		}
	}
}

func TestBifrostProviderCleanupNames_gemini(t *testing.T) {
	names := BifrostProviderCleanupNames("gemini")
	if len(names) < 2 {
		t.Fatalf("expected gemini + legacy aliases, got %v", names)
	}
	seen := map[string]bool{}
	for _, n := range names {
		seen[n] = true
	}
	if !seen["gemini"] || !seen["google"] {
		t.Fatalf("got %v", names)
	}
}

func TestBifrostKeyName_usesLLMID(t *testing.T) {
	id := uuid.MustParse("550e8400-e29b-41d4-a716-446655440000")
	llm := db.GratiaLLM{ID: id, Name: "gemini-embedding-2-preview"}
	if bifrostKeyName(llm) != id.String() {
		t.Fatalf("bifrost key name should be LLM id, got %q", bifrostKeyName(llm))
	}
}

func TestProviderSpecFromLLM_baseURLFromColumn(t *testing.T) {
	spec := providerSpecFromLLM(db.GratiaLLM{
		Provider: "openai",
		BaseURL:  pgtype.Text{String: "https://api.example.com/v1/", Valid: true},
	})
	if spec.NetworkConfig["base_url"] != "https://api.example.com/v1" {
		t.Fatalf("base_url = %v", spec.NetworkConfig["base_url"])
	}
}
