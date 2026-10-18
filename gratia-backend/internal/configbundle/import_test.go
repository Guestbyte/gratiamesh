package configbundle

import (
	"strings"
	"testing"

	"gratia/internal/datasources"
)

func TestParseArtifactRoundtrip(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{Include: []ResourceType{TypeLLMs, TypeAgents, TypeTools, TypeToolGroups, TypeKnowledge, TypeMCPServers}}
	scope.IncludeDependencies = true
	_, data, err := SelectAndPack(inv, scope, SecretsOmit, "test", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseArtifact(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if b.Manifest.SecretsMode != SecretsOmit {
		t.Fatalf("mode=%s", b.Manifest.SecretsMode)
	}
	if len(b.LLMs) == 0 || len(b.Agents) == 0 {
		t.Fatalf("expected llms/agents, got %d/%d", len(b.LLMs), len(b.Agents))
	}
	got := BundleToInventory(b)
	if len(DetectRemapCandidates(got)) == 0 {
		// mcp URL should be detected
		t.Fatal("expected remap candidates from mcp url")
	}
}

func TestParseEncryptedArtifact(t *testing.T) {
	inv := sampleInventory()
	scope := Scope{Include: []ResourceType{TypeLLMs}}
	_, data, err := SelectAndPack(inv, scope, SecretsEncrypted, "test", "import-pass-phrase")
	if err != nil {
		t.Fatal(err)
	}
	_, err = ParseArtifact(data, "")
	if err == nil {
		t.Fatal("expected passphrase error")
	}
	b, err := ParseArtifact(data, "import-pass-phrase")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.LLMs) != 2 {
		t.Fatalf("llms=%d", len(b.LLMs))
	}
	found := false
	for _, l := range b.LLMs {
		if l.APIKey != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("encrypted pack should keep api_key inside")
	}
}

func TestApplyReplacementsLongestFirst(t *testing.T) {
	inv := Inventory{
		MCPServers: []MCPServerDef{{Name: "poc", URL: "https://gratiamesh.dev.example/mcp"}},
		Datasources: []DatasourceDef{{Name: "pg", Kind: "postgres", Config: map[string]interface{}{
			"host": "db.dev.example",
		}}},
	}
	hits := ApplyReplacements(&inv, []Replacement{
		{From: "https://gratiamesh.dev.example", To: "https://prod.example"},
		{From: "gratiamesh.dev.example", To: "should-not-apply-to-url"},
		{From: "db.dev.example", To: "db.prod.example"},
	})
	if hits < 2 {
		t.Fatalf("hits=%d", hits)
	}
	if inv.MCPServers[0].URL != "https://prod.example/mcp" {
		t.Fatalf("url=%s", inv.MCPServers[0].URL)
	}
	if inv.Datasources[0].Config["host"] != "db.prod.example" {
		t.Fatalf("host=%v", inv.Datasources[0].Config["host"])
	}
}

func TestValidateReplacementsEmptyFrom(t *testing.T) {
	err := ValidateReplacements([]Replacement{{From: " ", To: "x"}})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestSecretsOmitDoesNotCarrySecretToNewDatasourceTarget(t *testing.T) {
	incoming := []byte(`{"host":"db.prod","password":""}`)
	existing := []byte(`{"host":"db.dev","password":"old-secret"}`)
	merged, err := datasources.MergeSecrets(incoming, existing)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(merged), "old-secret") {
		t.Fatalf("secret carried to a different destination: %s", merged)
	}
	if !strings.Contains(string(merged), "db.prod") {
		t.Fatalf("host not updated: %s", merged)
	}
}

func TestPackUsesSlugFilenames(t *testing.T) {
	inv := sampleInventory()
	inv.Knowledge[0].Slug = "faq-docs"
	inv.Datasources[0].Slug = "pg-main"
	scope := Scope{
		Include: []ResourceType{TypeKnowledge, TypeDatasources},
		Filters: map[string][]string{
			string(TypeKnowledge):   {"faq"},
			string(TypeDatasources): {"pg-main"},
		},
	}
	_, data, err := SelectAndPack(inv, scope, SecretsOmit, "test", "")
	if err != nil {
		t.Fatal(err)
	}
	files, err := Unpack(data)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := files[BundleRoot+"/knowledge/faq-docs.yaml"]; !ok {
		t.Fatalf("expected slug filename; got %v", keys(files))
	}
	if _, ok := files[BundleRoot+"/datasources/pg-main.yaml"]; !ok {
		t.Fatalf("expected ds slug filename; got %v", keys(files))
	}
	b, err := ParseArtifact(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Knowledge) != 1 || b.Knowledge[0].Slug != "faq-docs" {
		t.Fatalf("slug roundtrip: %+v", b.Knowledge)
	}
}
