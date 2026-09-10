package agents

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
)

func TestParseDiscoverInjectableNames(t *testing.T) {
	names := ParseDiscoverInjectableNames(`{
		"injectable":[{"name":"gm_sandbox_logs"},{"name":"gm_list_jobs"},{"name":"gm_discover_tools"}],
		"tools":[{"name":"ignored_when_injectable_set"}]
	}`)
	if len(names) != 2 || names[0] != "gm_sandbox_logs" || names[1] != "gm_list_jobs" {
		t.Fatalf("%v", names)
	}
	fallback := ParseDiscoverInjectableNames(`{"tools":[{"name":"gm_health"}]}`)
	if len(fallback) != 1 || fallback[0] != "gm_health" {
		t.Fatalf("%v", fallback)
	}
	if ParseDiscoverInjectableNames("not-json") != nil {
		t.Fatal("expected nil")
	}
}

func TestExpandTools(t *testing.T) {
	active := []Tool{{Name: "gm_health"}}
	catalog := []Tool{
		{Name: "gm_health"},
		{Name: "gm_sandbox_logs", Description: "logs"},
		{Name: "gm_deploy_sandbox"},
		{Name: "gm_list_jobs"},
	}
	n := ExpandTools(&active, catalog, []string{"gm_sandbox_logs", "gm_deploy_sandbox", "missing"}, 32, 8)
	if n != 2 {
		t.Fatalf("added=%d", n)
	}
	if len(active) != 3 {
		t.Fatalf("len=%d", len(active))
	}
	// Cap maxAdd
	active2 := []Tool{{Name: "a"}}
	cat2 := []Tool{{Name: "a"}, {Name: "b"}, {Name: "c"}, {Name: "d"}}
	n2 := ExpandTools(&active2, cat2, []string{"b", "c", "d"}, 32, 2)
	if n2 != 2 || len(active2) != 3 {
		t.Fatalf("maxAdd: n=%d len=%d", n2, len(active2))
	}
	// Cap maxActive
	active3 := []Tool{{Name: "a"}, {Name: "b"}}
	n3 := ExpandTools(&active3, cat2, []string{"c", "d"}, 2, 8)
	if n3 != 0 {
		t.Fatalf("maxActive should block: %d", n3)
	}
}

func TestIsDiscoverToolName(t *testing.T) {
	if !IsDiscoverToolName("gm_discover_tools") || !IsDiscoverToolName("discover_tools") {
		t.Fatal("expected true")
	}
	if IsDiscoverToolName("gm_list_tools") {
		t.Fatal("expected false")
	}
}

type rebindCaptureModel struct {
	lastTools []*schema.ToolInfo
}

func (m *rebindCaptureModel) Generate(context.Context, []*schema.Message, ...model.Option) (*schema.Message, error) {
	return nil, nil
}
func (m *rebindCaptureModel) Stream(context.Context, []*schema.Message, ...model.Option) (*schema.StreamReader[*schema.Message], error) {
	return nil, nil
}
func (m *rebindCaptureModel) BindTools([]*schema.ToolInfo) error { return nil }
func (m *rebindCaptureModel) WithTools(tools []*schema.ToolInfo) (model.ToolCallingChatModel, error) {
	cp := *m
	cp.lastTools = tools
	return &cp, nil
}

func TestRebindChatModelTools(t *testing.T) {
	m := &rebindCaptureModel{}
	bound, err := RebindChatModelTools(m, []Tool{
		{Name: "gm_x", Description: "x", Parameters: map[string]interface{}{"type": "object"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	got, ok := bound.(*rebindCaptureModel)
	if !ok || len(got.lastTools) != 1 || got.lastTools[0].Name != "gm_x" {
		t.Fatalf("%v %v", ok, got)
	}
}

func TestDiscoverResultRoundTripJSON(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{
		"injected_now": true,
		"injectable":   []map[string]string{{"name": "gm_a"}, {"name": "gm_b"}},
	})
	names := ParseDiscoverInjectableNames(string(raw))
	if len(names) != 2 {
		t.Fatal(names)
	}
}
