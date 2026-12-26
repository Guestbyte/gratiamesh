package configbundle

import (
	"strings"
	"testing"
)

func TestNewFeaturesRoundtripAndDependencyExpansion(t *testing.T) {
	tTrue := true
	tFalse := false
	inv := Inventory{
		AppSettings: &AppSettingsDef{
			LogLevel:                      "info",
			BrandingName:                  "Node Alpha",
			EvalHardGateEnabled:           &tTrue,
			TokenQuotaWarnPercent:         85,
			AlertDefaultRecipients:        []string{"ops@example.com"},
			AlertRules:                    map[string]interface{}{"quota": true},
			ModelPrices:                   map[string]interface{}{"openai/gpt-4o": map[string]interface{}{"input_per_1m": 2.5, "output_per_1m": 10.0}},
			MemoryConfig:                  map[string]interface{}{"enabled": true},
			RuntimeConfig:                 map[string]interface{}{"max_steps": 12},
			EvalOperationalConfig:         map[string]interface{}{"concurrency": 2},
			BifrostBreakerConfig:          map[string]interface{}{"threshold": 5},
			HnswPartialMinChunks:          500,
			KnowledgeDownloadMaxBytes:     10485760,
			DataProductBindRequiresPassed: &tFalse,
		},
		LLMs:        []LLMDef{{Name: "embed-1", Provider: "openai", ModelName: "text-embedding-3-small", Enabled: true}},
		Datasources: []DatasourceDef{{Name: "pg-warehouse", Kind: "postgres", Config: map[string]interface{}{"host": "db.dev.local"}}},
		Knowledge: []KnowledgeDef{
			{Name: "policy-docs", Slug: "policy-docs", SourceType: "upload", EmbeddingLLM: "embed-1"},
		},
		DataProducts: []DataProductDef{
			{
				Name:              "meridian.policies",
				DisplayName:       "Meridian Policies",
				Version:           "1.0.0",
				Status:            "production",
				Kind:              "metric",
				Formula:           "COUNT(DISTINCT policy_id)",
				Grain:             "policy_id",
				Anchors:           []interface{}{"meridian.policies"},
				SourceType:        "sql_query",
				Datasource:        "pg-warehouse",
				SourceConfig:      map[string]interface{}{"sql": "SELECT policy_id FROM policies", "api_key": "sk-secret-value-1234567890"},
				KnowledgeSources:  []DataProductKnowledgeLinkDef{{Knowledge: "policy-docs", MaterializeOnReindex: false, ExtractConfig: map[string]interface{}{"mode": "rag"}}},
				ConsumptionPolicy: "governed_only",
				FailClosed:        true,
			},
		},
		Glossary: []GlossaryDef{
			{
				Term:        "Active Policy",
				Definition:  "Policy currently in force",
				Synonyms:    []string{"in-force policy"},
				DataProduct: "meridian.policies",
				Knowledge:   "policy-docs",
				Status:      "production",
			},
		},
		OAuthClients: []OAuthClientDef{
			{
				ClientID:       "gratia_spa_demo",
				Name:           "Demo SPA",
				RedirectURIs:   []string{"https://app.dev.example/callback"},
				AllowedOrigins: []string{"https://app.dev.example"},
				AllowedScopes:  []string{"openid", "dp:read"},
				IsPublic:       true,
				Enabled:        true,
			},
		},
		Agents: []AgentDef{
			{
				Indicator:            "finops-analyst",
				Name:                 "FinOps Analyst",
				AgentType:            "chat",
				Enabled:              true,
				CostCenter:           "CC-FIN-01",
				StreamResponses:      &tTrue,
				ShowExecutionSteps:   &tFalse,
				RequireLiteralQuotes: true,
				PiiPolicy:            "deny",
				ToolHitl:             map[string]interface{}{"mode": "always"},
				ToolPolicy:           map[string]interface{}{"allow": []interface{}{"search_data_product"}},
				OutputSchema:         map[string]interface{}{"type": "object"},
				DataProducts:         []string{"meridian.policies"},
				Glossary:             []string{"Active Policy"},
			},
		},
	}

	// 1. Dependency expansion from agents alone pulls DP, glossary, knowledge, datasource, and embedding LLM.
	depScope := Scope{Include: []ResourceType{TypeAgents}, IncludeDependencies: true}
	sel, err := ResolveSelection(inv, depScope)
	if err != nil {
		t.Fatal(err)
	}
	if !sel.DataProducts["meridian.policies"] || !sel.Glossary["Active Policy"] || !sel.Knowledge["policy-docs"] || !sel.Datasources["pg-warehouse"] || !sel.LLMs["embed-1"] {
		t.Fatalf("dependency expansion incomplete: dp=%v gl=%v know=%v ds=%v llm=%v",
			sel.DataProducts, sel.Glossary, sel.Knowledge, sel.Datasources, sel.LLMs)
	}

	// 2. Full pack + parse round-trip in Mode A (SecretsOmit).
	fullScope := Scope{Include: AllResourceTypes}
	_, data, err := SelectAndPack(inv, fullScope, SecretsOmit, "0.37.0", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseArtifact(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if b.AppSettings == nil || b.AppSettings.ModelPrices == nil || b.AppSettings.TokenQuotaWarnPercent != 85 {
		t.Fatalf("app_settings new fields lost: %+v", b.AppSettings)
	}
	if len(b.Agents) != 1 || b.Agents[0].CostCenter != "CC-FIN-01" || b.Agents[0].PiiPolicy != "deny" || !b.Agents[0].RequireLiteralQuotes {
		t.Fatalf("agent new fields lost: %+v", b.Agents)
	}
	if len(b.Agents[0].DataProducts) != 1 || b.Agents[0].DataProducts[0] != "meridian.policies" {
		t.Fatalf("agent data_products lost: %+v", b.Agents[0].DataProducts)
	}
	if len(b.DataProducts) != 1 || b.DataProducts[0].Datasource != "pg-warehouse" || len(b.DataProducts[0].KnowledgeSources) != 1 {
		t.Fatalf("data_product roundtrip failed: %+v", b.DataProducts)
	}
	// Secret inside source_config must be redacted in Mode A.
	if _, hasKey := b.DataProducts[0].SourceConfig["api_key"]; hasKey || !b.DataProducts[0].HasSecret {
		t.Fatalf("data_product source_config secret not redacted: %+v", b.DataProducts[0].SourceConfig)
	}
	if len(b.Glossary) != 1 || b.Glossary[0].Term != "Active Policy" || b.Glossary[0].DataProduct != "meridian.policies" {
		t.Fatalf("glossary roundtrip failed: %+v", b.Glossary)
	}
	if len(b.OAuthClients) != 1 || b.OAuthClients[0].ClientID != "gratia_spa_demo" {
		t.Fatalf("oauth_clients roundtrip failed: %+v", b.OAuthClients)
	}

	// 3. Remap detection & replacement covers oauth_clients URLs.
	got := BundleToInventory(b)
	cands := DetectRemapCandidates(got)
	foundOAuth := false
	for _, c := range cands {
		if c.ResourceType == string(TypeOAuthClients) && c.Value == "https://app.dev.example/callback" {
			foundOAuth = true
		}
	}
	if !foundOAuth {
		t.Fatalf("expected oauth_clients redirect_uri in remap candidates: %+v", cands)
	}
	hits := ApplyReplacements(&got, []Replacement{{From: "https://app.dev.example", To: "https://app.prod.example"}})
	if hits < 2 || got.OAuthClients[0].RedirectURIs[0] != "https://app.prod.example/callback" || got.OAuthClients[0].AllowedOrigins[0] != "https://app.prod.example" {
		t.Fatalf("oauth_clients replacement failed: hits=%d client=%+v", hits, got.OAuthClients[0])
	}
}

func TestLegacyBundleBackwardsCompat(t *testing.T) {
	// Legacy bundle with only agents + app_settings and none of the new fields or dirs.
	inv := Inventory{
		AppSettings: &AppSettingsDef{LogLevel: "warn", BrandingName: "Legacy"},
		Agents:      []AgentDef{{Indicator: "legacy-bot", Name: "Legacy Bot", AgentType: "chat", Enabled: true}},
	}
	_, data, err := SelectAndPack(inv, Scope{Include: []ResourceType{TypeAppSettings, TypeAgents}}, SecretsOmit, "0.33.0", "")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ParseArtifact(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(b.DataProducts) != 0 || len(b.Glossary) != 0 || len(b.OAuthClients) != 0 {
		t.Fatalf("expected empty new slices on legacy bundle")
	}
	if b.Agents[0].CostCenter != "" || b.Agents[0].StreamResponses != nil {
		t.Fatalf("expected zero/nil defaults on legacy agent: %+v", b.Agents[0])
	}
	if b.AppSettings.ModelPrices != nil || b.AppSettings.EvalHardGateEnabled != nil {
		t.Fatalf("expected nil defaults on legacy app_settings: %+v", b.AppSettings)
	}
}

func TestAppSettingsMemoryConfigStripsRootTokenEnc(t *testing.T) {
	inv := Inventory{
		AppSettings: &AppSettingsDef{
			LogLevel: "info",
			MemoryConfig: map[string]interface{}{
				"enabled":        true,
				"base_url":       "http://memory.internal:8080",
				"root_token_enc": "v1:ciphertext-bound-to-source-master-key",
			},
			RuntimeConfig: map[string]interface{}{
				"max_steps":   12,
				"webhook_enc": "v1:other-encrypted-secret",
			},
		},
	}
	b, data, err := SelectAndPack(inv, Scope{Include: []ResourceType{TypeAppSettings}}, SecretsOmit, "0.37.0", "")
	if err != nil {
		t.Fatal(err)
	}
	files, err := Files(b)
	if err != nil {
		t.Fatal(err)
	}
	yamlBody := string(files[BundleRoot+"/app_settings.yaml"])
	if strings.Contains(yamlBody, "root_token_enc") || strings.Contains(yamlBody, "ciphertext-bound-to-source") {
		t.Fatalf("app_settings.yaml leaked memory_config.root_token_enc:\n%s", yamlBody)
	}
	if strings.Contains(yamlBody, "webhook_enc") {
		t.Fatalf("app_settings.yaml leaked runtime_config.webhook_enc:\n%s", yamlBody)
	}
	parsed, err := ParseArtifact(data, "")
	if err != nil {
		t.Fatal(err)
	}
	if parsed.AppSettings.MemoryConfig["enabled"] != true || parsed.AppSettings.MemoryConfig["base_url"] != "http://memory.internal:8080" {
		t.Fatalf("non-secret memory_config fields lost: %+v", parsed.AppSettings.MemoryConfig)
	}
	if _, leaked := parsed.AppSettings.MemoryConfig["root_token_enc"]; leaked {
		t.Fatalf("root_token_enc survived round-trip")
	}
}

func TestMergePreservedSecretsKeepsTargetRootTokenEnc(t *testing.T) {
	existing := map[string]interface{}{
		"enabled":        false,
		"base_url":       "http://old:8080",
		"root_token_enc": "v1:target-instance-token",
	}
	// Case 1: bundle omits root_token_enc
	merged := mergePreservedSecrets(map[string]interface{}{
		"enabled":  true,
		"base_url": "http://new:8080",
	}, existing)
	if merged["root_token_enc"] != "v1:target-instance-token" {
		t.Fatalf("expected target root_token_enc preserved, got %v", merged["root_token_enc"])
	}
	if merged["enabled"] != true || merged["base_url"] != "http://new:8080" {
		t.Fatalf("incoming non-secret fields not applied: %+v", merged)
	}
	// Case 2: bundle sends empty string for root_token_enc
	mergedEmpty := mergePreservedSecrets(map[string]interface{}{
		"enabled":        true,
		"root_token_enc": "",
	}, existing)
	if mergedEmpty["root_token_enc"] != "v1:target-instance-token" {
		t.Fatalf("expected target root_token_enc preserved on empty string, got %v", mergedEmpty["root_token_enc"])
	}
}
