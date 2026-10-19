package guardrails

import "testing"

func TestClassifyTool(t *testing.T) {
	cases := []struct {
		name, typ, want string
	}{
		{"gm_list_agents", "platform", RiskRead},
		{"gm_delete_agent", "platform", RiskDangerous},
		{"gm_update_agent", "platform", RiskMutating},
		{"search_knowledge", "rag", RiskRead},
		{"post_invoice", "http", RiskMutating},
	}
	for _, tc := range cases {
		if got := ClassifyTool(tc.name, tc.typ); got != tc.want {
			t.Fatalf("%s/%s = %s, want %s", tc.name, tc.typ, got, tc.want)
		}
	}
}

func TestRequiresHITLOptIn(t *testing.T) {
	off := ToolHITL{}
	if RequiresHITL(RiskDangerous, off) || RequiresHITL(RiskMutating, off) {
		t.Fatal("default policy must not pause")
	}
	on := ToolHITL{Mutating: true, Dangerous: true}
	if !RequiresHITL(RiskDangerous, on) || !RequiresHITL(RiskMutating, on) {
		t.Fatal("opt-in policy must pause write tiers")
	}
	if RequiresHITL(RiskRead, on) {
		t.Fatal("read tools never pause")
	}
}

func TestNormalizePIIPolicy(t *testing.T) {
	if NormalizePIIPolicy(" DENY ") != "deny" {
		t.Fatal("deny")
	}
	if NormalizePIIPolicy("nope") != "allow" {
		t.Fatal("allow")
	}
}
