package llmgateway

import (
	"testing"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
)

func TestAzureKeyConfigFromLLM(t *testing.T) {
	cfg := azureKeyConfigFromLLM(db.GratiaLLM{
		Provider: "azure",
		BaseURL:  pgtype.Text{String: "https://ex.openai.azure.com", Valid: true},
		Extra:    []byte(`{"azure_deployments":{"gpt-4o":"dep-4o"}}`),
	}, "gpt-4o")
	if cfg == nil {
		t.Fatal("expected config")
	}
	if cfg["endpoint"] != "https://ex.openai.azure.com" {
		t.Fatalf("endpoint=%v", cfg["endpoint"])
	}
	deps := cfg["deployments"].(map[string]string)
	if deps["gpt-4o"] != "dep-4o" {
		t.Fatalf("deps=%v", deps)
	}
	if azureKeyConfigFromLLM(db.GratiaLLM{Provider: "openai"}, "x") != nil {
		t.Fatal("non-azure must be nil")
	}
}
