package workspace

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestValidateNoContextLeak_DirectBindings(t *testing.T) {
	inetCfg := Config{Enabled: true, Network: NetworkConfig{Mode: NetworkModeInternet}}
	noneCfg := Config{Enabled: true, Network: NetworkConfig{Mode: NetworkModeNone}}

	// Clean internet agent -> allowed.
	if err := ValidateNoContextLeak(context.Background(), nil, AgentContextBindings{SandboxConfig: inetCfg}); err != nil {
		t.Fatalf("clean internet agent should pass, got: %v", err)
	}
	// Private bindings with network=none -> allowed.
	if err := ValidateNoContextLeak(context.Background(), nil, AgentContextBindings{
		KnowledgeIDs:   []uuid.UUID{uuid.New()},
		DataProductIDs: []uuid.UUID{uuid.New()},
		GlossaryIDs:    []uuid.UUID{uuid.New()},
		ContextPolicy:  []byte(`{"sql_connections":[{"datasource_id":"00000000-0000-0000-0000-000000000001"}]}`),
		SandboxConfig:  noneCfg,
	}); err != nil {
		t.Fatalf("network=none with private bindings should pass, got: %v", err)
	}

	cases := []struct {
		name string
		b    AgentContextBindings
		want string
	}{
		{"knowledge", AgentContextBindings{KnowledgeIDs: []uuid.UUID{uuid.New()}, SandboxConfig: inetCfg}, "Knowledge/RAG"},
		{"data_products", AgentContextBindings{DataProductIDs: []uuid.UUID{uuid.New()}, SandboxConfig: inetCfg}, "Data Products"},
		{"glossary", AgentContextBindings{GlossaryIDs: []uuid.UUID{uuid.New()}, SandboxConfig: inetCfg}, "Glosario"},
		{"sql_connections", AgentContextBindings{ContextPolicy: []byte(`{"sql_connections":[{"datasource_id":"00000000-0000-0000-0000-000000000001"}]}`), SandboxConfig: inetCfg}, "conexiones SQL"},
		{"sandbox_sources", AgentContextBindings{SandboxConfig: Config{Enabled: true, Network: NetworkConfig{Mode: NetworkModeInternet}, Sources: SourcesConfig{MyDocuments: true}}}, "fuentes privadas"},
	}
	for _, tc := range cases {
		err := ValidateNoContextLeak(context.Background(), nil, tc.b)
		if err == nil {
			t.Fatalf("%s: expected error, got nil", tc.name)
		}
		if !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%s: expected error mentioning %q, got %q", tc.name, tc.want, err.Error())
		}
	}
}
