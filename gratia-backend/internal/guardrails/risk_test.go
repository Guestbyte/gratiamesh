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
		{"upsert_record", "", RiskMutating},
		{"delete_record", "", RiskDangerous},
		{"create_data_product", "", RiskMutating},
		{"extend_data_product", "", RiskMutating},
	}
	for _, tc := range cases {
		if got := ClassifyTool(tc.name, tc.typ); got != tc.want {
			t.Fatalf("%s/%s = %s, want %s", tc.name, tc.typ, got, tc.want)
		}
	}
}

func TestRequiresHITLOptIn(t *testing.T) {
	off := ToolHITL{}
	if RequiresHITL("gm_delete_agent", RiskDangerous, off) || RequiresHITL("post", RiskMutating, off) {
		t.Fatal("default policy must not pause")
	}
	on := ToolHITL{Mutating: true, Dangerous: true}
	if !RequiresHITL("gm_delete_agent", RiskDangerous, on) || !RequiresHITL("post", RiskMutating, on) {
		t.Fatal("opt-in policy must pause write tiers")
	}
	if RequiresHITL("search", RiskRead, on) {
		t.Fatal("read tools never pause via tier alone")
	}
	named := ToolHITL{Tools: []string{"enviar_email"}}
	if !RequiresHITL("enviar_email", RiskRead, named) {
		t.Fatal("allowlist must pause even read-tier tools")
	}
	if RequiresHITL("other", RiskRead, named) {
		t.Fatal("non-listed tools must not pause")
	}
}

func TestHITLTTL(t *testing.T) {
	p := ToolHITL{}
	if p.EffectiveTTL().Hours() != 24 {
		t.Fatal("default ttl")
	}
	p.TTLHours = 200
	if p.EffectiveTTL().Hours() != 168 {
		t.Fatal("max ttl")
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

func TestMandatoryHITLAndColumnRisk(t *testing.T) {
	if ClassifyTool("alter_data_product_column", "platform") != RiskMutating {
		t.Fatalf("expected alter_data_product_column to be mutating")
	}
	if ClassifyTool("delete_data_product_column", "platform") != RiskDangerous {
		t.Fatalf("expected delete_data_product_column to be dangerous")
	}
	for _, must := range []string{"create_data_product", "delete_data_product_column", "delete_record"} {
		if !MandatoryHITL(must) {
			t.Fatalf("expected MandatoryHITL(%q) == true", must)
		}
	}
	for _, opt := range []string{"extend_data_product", "alter_data_product_column", "list_records"} {
		if MandatoryHITL(opt) {
			t.Fatalf("expected MandatoryHITL(%q) == false", opt)
		}
	}
}
