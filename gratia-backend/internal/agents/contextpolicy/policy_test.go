package contextpolicy

import (
	"testing"

	"github.com/cloudwego/eino/schema"
)

func TestTruncateToolResult(t *testing.T) {
	got := TruncateToolResult(stringsRepeat("a", 100), 10)
	if !stringsHasPrefix(got, "aaaaaaaaaa…[truncated") {
		t.Fatalf("unexpected: %q", got)
	}
}

func TestApplyHistory(t *testing.T) {
	msgs := []*schema.Message{
		{Role: schema.User, Content: "one"},
		{Role: schema.Assistant, Content: "two"},
		{Role: schema.User, Content: "three"},
		{Role: schema.Assistant, Content: "four"},
		{Role: schema.User, Content: "five"},
	}
	p := &Policy{SummarizeWhenMessagesGt: 3, KeepRecentMessages: 2}
	out := ApplyHistory(msgs, p)
	if len(out) != 3 { // summary + 2 recent
		t.Fatalf("len=%d", len(out))
	}
	if out[0].Role != schema.System || !stringsContains(out[0].Content, "Session summary") {
		t.Fatalf("expected summary system msg, got %#v", out[0])
	}
	if out[1].Content != "four" || out[2].Content != "five" {
		t.Fatalf("recent mismatch: %q %q", out[1].Content, out[2].Content)
	}
}

func TestPruneOldToolResults(t *testing.T) {
	history := []*schema.Message{
		{Role: schema.User, Content: "q"},
		{Role: schema.Assistant, Content: "", ToolCalls: []schema.ToolCall{{ID: "1", Function: schema.FunctionCall{Name: "a"}}}},
		{Role: schema.Tool, Name: "a", Content: stringsRepeat("x", 100), ToolCallID: "1"},
		{Role: schema.Assistant, Content: "", ToolCalls: []schema.ToolCall{{ID: "2", Function: schema.FunctionCall{Name: "b"}}}},
		{Role: schema.Tool, Name: "b", Content: "keep-me", ToolCallID: "2"},
	}
	out := PruneOldToolResults(history, 1)
	if !stringsContains(out[2].Content, "[pruned: a") {
		t.Fatalf("expected pruned a, got %q", out[2].Content)
	}
	if out[4].Content != "keep-me" {
		t.Fatalf("expected keep b, got %q", out[4].Content)
	}
}

func TestFilterToolsSemantic(t *testing.T) {
	metas := []ToolMeta{
		{Name: "gm_health", Description: "system health"},
		{Name: "gm_list_sandboxes", Description: "list sandboxes mcp"},
		{Name: "gm_create_user", Description: "create user account"},
		{Name: "search_knowledge", Description: "rag search"},
	}
	p := &Policy{ToolRetrieval: ToolRetrievalSemantic, ToolCore: []string{"gm_health"}, ToolTopK: 1}
	idx := FilterTools(metas, "deploy sandbox logs", p, map[string]struct{}{"search_knowledge": {}})
	names := map[string]bool{}
	for _, i := range idx {
		names[metas[i].Name] = true
	}
	if !names["gm_health"] || !names["search_knowledge"] {
		t.Fatalf("core/always missing: %v", names)
	}
	if !names["gm_list_sandboxes"] {
		t.Fatalf("expected sandbox tool selected, got %v", names)
	}
	if names["gm_create_user"] {
		t.Fatalf("did not expect create_user: %v", names)
	}
}

func stringsRepeat(s string, n int) string {
	b := make([]byte, 0, len(s)*n)
	for i := 0; i < n; i++ {
		b = append(b, s...)
	}
	return string(b)
}

func stringsHasPrefix(s, p string) bool {
	return len(s) >= len(p) && s[:len(p)] == p
}

func stringsContains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && (s == sub || len(s) > 0 && contains(s, sub)))
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestParseSQLConnectionsPreservesOtherFields(t *testing.T) {
	raw := []byte(`{"progress_narration":{"mode":"conversational","style":"chat_bubbles"},"sql_connections":[{"datasource_id":"11111111-1111-1111-1111-111111111111","schemas":["meridian"],"max_rows":50}],"sql_rate_per_min":30}`)
	p, err := Parse(raw)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if p.PruneToolResultsAfterRounds != 2 || p.ProgressMode() != ProgressModeConversational || len(p.SQLConnections) != 1 || p.SQLConnections[0].Schemas[0] != "meridian" || p.SQLRatePerMin != 30 {
		t.Fatalf("unexpected policy: %+v", p)
	}
	// Reject empty schemas
	if _, err := Parse([]byte(`{"sql_connections":[{"datasource_id":"11111111-1111-1111-1111-111111111111","schemas":[]}]}`)); err == nil {
		t.Fatal("expected error for empty schemas")
	}
	// Reject forbidden system schema
	if _, err := Parse([]byte(`{"sql_connections":[{"datasource_id":"11111111-1111-1111-1111-111111111111","schemas":["gratia"]}]}`)); err == nil {
		t.Fatal("expected error for forbidden schema gratia")
	}
}
