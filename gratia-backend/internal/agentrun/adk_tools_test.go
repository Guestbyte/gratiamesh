package agentrun

import (
	"context"
	"encoding/json"
	"testing"

	"gratia/internal/agents"
)

func TestGratiaToolsToEino_MapsNamesAndSchema(t *testing.T) {
	tools := []agents.Tool{
		{
			Name: "search",
			Description: "search docs",
			Parameters: map[string]interface{}{
				"type": "object",
				"properties": map[string]interface{}{
					"q": map[string]interface{}{"type": "string"},
				},
			},
			Run: func(ctx context.Context, args json.RawMessage) (string, error) { return "ok", nil },
		},
	}
	out, err := gratiaToolsToEino(tools)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 tool, got %d", len(out))
	}
	info, err := out[0].Info(context.Background())
	if err != nil {
		t.Fatalf("Info: %v", err)
	}
	if info.Name != "search" {
		t.Fatalf("expected name 'search', got %q", info.Name)
	}
	if info.Desc != "search docs" {
		t.Fatalf("expected desc 'search docs', got %q", info.Desc)
	}
}

func TestGratiaToolsToEino_SkipsEmptyNames(t *testing.T) {
	tools := []agents.Tool{
		{Name: "", Description: "x"},
		{Name: "kept", Description: "y"},
	}
	out, err := gratiaToolsToEino(tools)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(out) != 1 {
		t.Fatalf("expected 1 tool (skipping empty), got %d", len(out))
	}
	if out[0] == nil {
		t.Fatal("expected non-nil tool on the kept entry")
	}
}

func TestGratiaToolToEino_EmptyNameIsError(t *testing.T) {
	if _, err := gratiaToolToEino(agents.Tool{Name: ""}); err == nil {
		t.Fatal("expected error for empty tool name")
	}
}

func TestGratiaToolAdapter_InvokableRun_PassesArgsAsRawJSON(t *testing.T) {
	var gotArgs json.RawMessage
	tool := agents.Tool{
		Name: "echo",
		Run: func(_ context.Context, args json.RawMessage) (string, error) {
			gotArgs = args
			return "ok", nil
		},
	}
	bt, err := gratiaToolToEino(tool)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	out, err := bt.InvokableRun(context.Background(), `{"q":"hello"}`)
	if err != nil {
		t.Fatalf("InvokableRun: %v", err)
	}
	if out != "ok" {
		t.Fatalf("expected 'ok', got %q", out)
	}
	if string(gotArgs) != `{"q":"hello"}` {
		t.Fatalf("expected args %q, got %q", `{"q":"hello"}`, string(gotArgs))
	}
}
