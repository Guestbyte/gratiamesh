package guardrails

import "testing"

func TestToolAllowed_AllowDeny(t *testing.T) {
	p := ToolPolicy{Allow: []string{"Add", "search_knowledge"}, Deny: []string{"add"}}
	if ToolAllowed("add", p) {
		t.Fatal("deny must win over allow")
	}
	if !ToolAllowed("search_knowledge", p) {
		t.Fatal("allowed tool should pass")
	}
	if ToolAllowed("gm_delete_agent", p) {
		t.Fatal("tool outside allowlist should fail")
	}
}

func TestToolAllowed_EmptyAllow(t *testing.T) {
	p := ToolPolicy{Deny: []string{"gm_delete_agent"}}
	if !ToolAllowed("add", p) {
		t.Fatal("empty allowlist should permit other tools")
	}
	if ToolAllowed("gm_delete_agent", p) {
		t.Fatal("denied tool should fail")
	}
}

func TestParseToolPolicy_RoundTrip(t *testing.T) {
	raw := MarshalToolPolicy(ToolPolicy{Allow: []string{" Add "}, Deny: []string{"GM_Delete_Agent", "add"}})
	got := ParseToolPolicy(raw)
	if len(got.Allow) != 1 || got.Allow[0] != "add" {
		t.Fatalf("allow = %#v", got.Allow)
	}
	if len(got.Deny) != 2 {
		t.Fatalf("deny = %#v", got.Deny)
	}
}
