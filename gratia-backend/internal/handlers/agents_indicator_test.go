package handlers

import (
	"testing"

	"gratia/internal/db"
)

func TestSlugifyAgentName(t *testing.T) {
	cases := map[string]string{
		"Asistente Ventas": "asistente-ventas",
		"  RAG Bot  ":      "rag-bot",
		"___":              "agent",
		"":                 "agent",
		"Agent007":         "agent007",
	}
	for in, want := range cases {
		if got := slugifyAgentName(in); got != want {
			t.Errorf("slugifyAgentName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestResolveUniqueIndicator(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)

	ind, err := resolveUniqueIndicator(t.Context(), queries, "My Test Agent", "")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if ind != "my-test-agent" {
		t.Fatalf("expected my-test-agent, got %q", ind)
	}

	llm, err := queries.CreateLLM(t.Context(), db.CreateLLMParams{
		Name: "ind-llm-" + ind, Provider: "openai", ModelName: "gpt-4o", Enabled: true,
	})
	if err != nil {
		t.Fatalf("create llm: %v", err)
	}
	cleanupLLM(t, queries, llm.ID)

	agent, err := queries.CreateAgent(t.Context(), db.CreateAgentParams{
		Indicator:           ind,
		Name:                "My Test Agent",
		AgentType:           "leaf",
		Enabled:             true,
		ChatMemoryLimit:     10,
		OrchestrationConfig: []byte("{}"),
	})
	if err != nil {
		t.Fatalf("create agent: %v", err)
	}
	cleanupAgent(t, queries, agent.ID)

	ind2, err := resolveUniqueIndicator(t.Context(), queries, "My Test Agent", "")
	if err != nil {
		t.Fatalf("resolve2: %v", err)
	}
	if ind2 != "my-test-agent-2" {
		t.Fatalf("expected my-test-agent-2, got %q", ind2)
	}
}
