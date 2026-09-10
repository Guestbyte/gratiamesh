package agentrun

import (
	"testing"

	"gratia/internal/agents"
)

func TestBindTools_UsesToolParametersSchema(t *testing.T) {
	tools := []agents.Tool{{
		Name:        "search_graph_nodes",
		Description: "search graph",
		Parameters: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"knowledge_id": map[string]interface{}{"type": "string"},
				"query":        map[string]interface{}{"type": "string"},
			},
			"required": []string{"knowledge_id", "query"},
		},
	}}
	info, err := toolParamsSchema(tools[0].Parameters)
	if err != nil {
		t.Fatalf("toolParamsSchema: %v", err)
	}
	if info == nil {
		t.Fatal("expected non-nil schema")
	}
}

func TestBindTools_FallsBackOnEmptyParameters(t *testing.T) {
	if _, err := toolParamsSchema(nil); err == nil {
		t.Fatal("expected error for empty parameters")
	}
}
