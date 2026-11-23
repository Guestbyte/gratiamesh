package dataproducts

import (
	"encoding/json"
	"testing"
)

func freeQualityRules(types ...string) []any {
	rules := make([]any, 0, len(types))
	for _, typ := range types {
		rules = append(rules, map[string]any{
			"id":      "rule_" + typ,
			"type":    typ,
			"enabled": true,
			"config":  map[string]any{"max_age_hours": 24},
		})
	}
	return rules
}

func TestCertifyGatePassesOnCompleteInput(t *testing.T) {
	out := CertifyGate(CertifyInput{
		Kind:                "dataset",
		OwnerFunction:       "data-team",
		QualityRules:        freeQualityRules("freshness", "completeness"),
		RequireQualityRules: true,
	})
	if !out.Passed {
		t.Fatalf("expected pass, got %+v", out)
	}
	if out.HardFailures != 0 {
		t.Fatalf("expected 0 hard failures, got %d", out.HardFailures)
	}
}

func TestCertifyGateFailsWithoutOwner(t *testing.T) {
	out := CertifyGate(CertifyInput{
		Kind:                "dataset",
		OwnerFunction:       "   ",
		QualityRules:        freeQualityRules("freshness"),
		RequireQualityRules: true,
	})
	if out.Passed {
		t.Fatal("expected gate to fail without owner")
	}
	if !findingItem(out, "owner") {
		t.Fatalf("expected owner item, got %+v", out.Items)
	}
}

func TestCertifyGateRequiresAtLeastOneEnabledRule(t *testing.T) {
	// disabled freshness only => not enough
	out := CertifyGate(CertifyInput{
		Kind:          "dataset",
		OwnerFunction: "data-team",
		QualityRules: []any{
			map[string]any{"id": "r1", "type": "freshness", "enabled": false, "config": map[string]any{"max_age_hours": 24}},
		},
		RequireQualityRules: true,
	})
	if out.Passed {
		t.Fatal("expected gate to fail with only disabled rules")
	}
	if !findingItem(out, "quality_rules") {
		t.Fatalf("expected quality_rules item, got %+v", out.Items)
	}
	// empty rules array also fails
	out2 := CertifyGate(CertifyInput{
		Kind:                "dataset",
		OwnerFunction:       "data-team",
		QualityRules:        []any{},
		RequireQualityRules: true,
	})
	if out2.Passed {
		t.Fatal("expected gate to fail with empty rules")
	}
}

func TestCertifyGateRejectsWhenQualityRulesNotRequired(t *testing.T) {
	out := CertifyGate(CertifyInput{
		Kind:                "dataset",
		OwnerFunction:       "data-team",
		QualityRules:        nil,
		RequireQualityRules: false,
	})
	if !out.Passed {
		t.Fatalf("expected pass when rules not required, got %+v", out)
	}
}

func TestCertifyGateMetricRequiresFormulaAndGrain(t *testing.T) {
	out := CertifyGate(CertifyInput{
		Kind:                "metric",
		OwnerFunction:       "data-team",
		QualityRules:        freeQualityRules("freshness"),
		RequireQualityRules: true,
	})
	if out.Passed {
		t.Fatal("expected metric without formula/grain to fail")
	}
	if !findingItem(out, "metric_formula") || !findingItem(out, "metric_grain") {
		t.Fatalf("expected metric formula+grain items, got %+v", out.Items)
	}
	if !findingItem(out, "metric_anchors") || !findingItem(out, "metric_glossary_link") {
		t.Fatalf("expected metric anchors+glossary items, got %+v", out.Items)
	}

	out2 := CertifyGate(CertifyInput{
		Kind:                "metric",
		Formula:             "sum(revenue)/count(orders)",
		Grain:               "daily",
		OwnerFunction:       "data-team",
		QualityRules:        freeQualityRules("freshness"),
		RequireQualityRules: true,
		Anchors:             []any{"entity_order", "entity_customer"},
		HasGlossaryLink:     true,
	})
	if !out2.Passed {
		t.Fatalf("expected complete metric to pass, got %+v", out2)
	}
}

func TestCertifyGateMetricRejectsRecordsEnabled(t *testing.T) {
	out := CertifyGate(CertifyInput{
		Kind:                "metric",
		Formula:             "SUM(x)",
		Grain:               "daily",
		OwnerFunction:       "Finance",
		QualityRules:        freeQualityRules("freshness"),
		RequireQualityRules: true,
		Anchors:             []string{"entity_order"},
		HasGlossaryLink:     true,
		RecordsEnabled:      true,
	})
	if out.Passed || !findingItem(out, "metric_no_records") {
		t.Fatalf("expected metric_no_records fail, got %+v", out)
	}
}

func TestRefuseBlindProduction(t *testing.T) {
	if err := RefuseBlindProduction("production"); err == nil {
		t.Fatal("expected error for production")
	}
	if err := RefuseBlindProduction("in_review"); err != nil {
		t.Fatalf("in_review should be allowed: %v", err)
	}
}

func TestCertifyGateOntologyShapeRelationship(t *testing.T) {
	out := CertifyGate(CertifyInput{
		Kind:                 "relationship",
		OwnerFunction:        "data-team",
		QualityRules:         freeQualityRules("freshness"),
		RequireQualityRules:  true,
		RequireOntologyShape: true,
	})
	if out.Passed {
		t.Fatal("expected relationship without endpoints to fail shape")
	}
	if !findingItem(out, "ontology_shape") {
		t.Fatalf("expected ontology_shape item, got %+v", out.Items)
	}

	out2 := CertifyGate(CertifyInput{
		Kind:                 "relationship",
		OwnerFunction:        "data-team",
		QualityRules:         freeQualityRules("freshness"),
		RequireQualityRules:  true,
		RequireOntologyShape: true,
		RelType:              "held_by",
		RelSource:            "claim:C-1",
		RelTarget:            "holder:PH-1",
	})
	if !out2.Passed {
		t.Fatalf("expected named relationship to pass, got %+v", out2)
	}

	out3 := CertifyGate(CertifyInput{
		Kind:                 "entity",
		OwnerFunction:        "data-team",
		QualityRules:         freeQualityRules("freshness"),
		RequireQualityRules:  true,
		RequireOntologyShape: true,
		EntityLabel:          "policy",
	})
	if !out3.Passed {
		t.Fatalf("expected entity shape to pass, got %+v", out3)
	}
}

func TestCertifyGateReconciliation(t *testing.T) {
	// required but no run
	out := CertifyGate(CertifyInput{
		Kind:                    "dataset",
		OwnerFunction:           "data-team",
		QualityRules:            freeQualityRules("freshness"),
		RequireQualityRules:     true,
		RequireReconciliationOk: true,
	})
	if out.Passed {
		t.Fatal("expected fail without reconciliation record")
	}
	// last reconciliation failed
	out2 := CertifyGate(CertifyInput{
		Kind:                    "dataset",
		OwnerFunction:           "data-team",
		QualityRules:            freeQualityRules("freshness"),
		RequireQualityRules:     true,
		RequireReconciliationOk: true,
		HasReconciliation:       true,
		LastReconciliationOk:    false,
	})
	if out2.Passed {
		t.Fatal("expected fail on failed reconciliation")
	}
	// ok
	out3 := CertifyGate(CertifyInput{
		Kind:                    "dataset",
		OwnerFunction:           "data-team",
		QualityRules:            freeQualityRules("freshness"),
		RequireQualityRules:     true,
		RequireReconciliationOk: true,
		HasReconciliation:       true,
		LastReconciliationOk:    true,
	})
	if !out3.Passed {
		t.Fatalf("expected pass on ok reconciliation, got %+v", out3)
	}
}

func TestNormalizeQualityRules(t *testing.T) {
	raw, err := NormalizeQualityRules(freeQualityRules("freshness"))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	var back []any
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if len(back) != 1 {
		t.Fatalf("expected 1 rule, got %d", len(back))
	}

	if _, err := NormalizeQualityRules("not-an-array"); err == nil {
		t.Fatal("expected error for non-array input")
	}
	if _, err := NormalizeQualityRules([]any{"not-object"}); err == nil {
		t.Fatal("expected error for non-object entry")
	}
	if _, err := NormalizeQualityRules([]any{map[string]any{"type": "bogus"}}); err == nil {
		t.Fatal("expected error for invalid rule type")
	}
	// nil -> empty array, no error
	if raw, err := NormalizeQualityRules(nil); err != nil || string(raw) != "[]" {
		t.Fatalf("nil should become [], got %s err=%v", raw, err)
	}
}

func TestParseQualityRules(t *testing.T) {
	if ParseQualityRules(nil) != nil {
		t.Fatal("nil raw should parse to nil")
	}
	if ParseQualityRules([]byte("not json")) != nil {
		t.Fatal("invalid json should parse to nil")
	}
	v := ParseQualityRules([]byte(`[{"type":"freshness"}]`))
	list, ok := v.([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("expected 1 rule, got %#v", v)
	}
}

func TestStatusHelpers(t *testing.T) {
	if !IsProductionStatus("production") || !IsProductionStatus("published") {
		t.Fatal("production/published should be production status")
	}
	if IsProductionStatus("in_review") {
		t.Fatal("in_review should not be production")
	}
	for _, s := range []string{"draft", "suggested", "in_review", "production", "published"} {
		if !StatusIsCertifiable(s) {
			t.Fatalf("%q should be certifiable", s)
		}
	}
	for _, s := range []string{"archived", "rejected", "bogus"} {
		if StatusIsCertifiable(s) {
			t.Fatalf("%q should not be certifiable", s)
		}
	}
}

func findingItem(out GateOutcome, key string) bool {
	for _, it := range out.Items {
		if it.Key == key {
			return true
		}
	}
	return false
}
