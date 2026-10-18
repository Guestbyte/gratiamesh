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

func TestBifrostModelID_stripsDuplicateProviderPrefix(t *testing.T) {
	tests := []struct {
		provider, model, want string
	}{
		{"google", "google/gemini-embedding-2-preview", "gemini/gemini-embedding-2-preview"},
		{"google", "gemini/gemini-embedding-2-preview", "gemini/gemini-embedding-2-preview"},
		{"openai", "openai/text-embedding-3-small", "openai/text-embedding-3-small"},
		{"openai", "custom/foo", "openai/custom/foo"},
	}
	for _, tc := range tests {
		got := BifrostModelID(tc.provider, tc.model)
		if got != tc.want {
			t.Fatalf("BifrostModelID(%q, %q) = %q, want %q", tc.provider, tc.model, got, tc.want)
		}
	}
}

func TestProviderSpecFromLLM_skipsInternalMetadata(t *testing.T) {
	extra, err := json.Marshal(map[string]interface{}{
		"gm": map[string]interface{}{"type": "embeddings"},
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
		if _, ok := spec.NetworkConfig["gm"]; ok {
			t.Fatalf("gm metadata must not be sent to Bifrost network_config")
		}
	}

	legacyExtra, err := json.Marshal(map[string]interface{}{
		"sofia": map[string]interface{}{"type": "embeddings"},
	})
	if err != nil {
		t.Fatal(err)
	}
	legacySpec := providerSpecFromLLM(db.GratiaLLM{
		Provider: "google",
		Extra:    legacyExtra,
	})
	if legacySpec.NetworkConfig != nil {
		if _, ok := legacySpec.NetworkConfig["sofia"]; ok {
			t.Fatalf("legacy sofia metadata must not be sent to Bifrost network_config")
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

func TestKeyBelongsToLLM(t *testing.T) {
	const (
		llmID       = "8420fe0f-098f-4185-8389-3be4be53c9a7"
		displayName = "my-embedder"
	)
	tests := []struct {
		name                       string
		keyID, keyName, llmIDArg   string
		displayNameArg             string
		want                       bool
	}{
		{"match by id field", llmID, "anything", llmID, displayName, true},
		{"match by name == id (current convention)", "internal-bifrost-id", llmID, llmID, displayName, true},
		{"match by name == displayName (legacy)", "internal-bifrost-id", displayName, llmID, displayName, true},
		{"no match", "internal", "other", llmID, displayName, false},
		{"empty llmID and displayName never matches", "x", "x", "", "", false},
		{"empty displayName ignored", "x", "my-embedder", llmID, "", false},
	}
	for _, tc := range tests {
		got := keyBelongsToLLM(tc.keyID, tc.keyName, tc.llmIDArg, tc.displayNameArg)
		if got != tc.want {
			t.Errorf("%s: keyBelongsToLLM(%q, %q, %q, %q) = %v, want %v",
				tc.name, tc.keyID, tc.keyName, tc.llmIDArg, tc.displayNameArg, got, tc.want)
		}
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

func TestProviderSpecFromLLM_openRouterStripsTrailingV1(t *testing.T) {
	spec := providerSpecFromLLM(db.GratiaLLM{
		Provider: "openrouter",
		BaseURL:  pgtype.Text{String: "https://openrouter.ai/api/v1", Valid: true},
	})
	want := "https://openrouter.ai/api"
	if spec.NetworkConfig["base_url"] != want {
		t.Fatalf("base_url = %v, want %v", spec.NetworkConfig["base_url"], want)
	}
}
