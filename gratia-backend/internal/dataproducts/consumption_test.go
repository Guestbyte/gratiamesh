package dataproducts

import (
	"strings"
	"testing"
	"time"
)

func TestConsumptionAllowedMatrix(t *testing.T) {
	cases := []struct {
		status, policy string
		allow          bool
	}{
		{"failed", PolicyRefuse, false},
		{"failed", PolicyWarn, true},
		{"degraded", PolicyRefuse, true},
		{"unknown", PolicyRefuse, true},
		{"passed", PolicyRefuse, true},
		{"failed", "", true},
	}
	for _, c := range cases {
		allow, code := ConsumptionAllowed(c.status, c.policy)
		if allow != c.allow {
			t.Fatalf("%s/%s: allow=%v want %v", c.status, c.policy, allow, c.allow)
		}
		if !allow && code != CodeContractFailed {
			t.Fatalf("code=%q", code)
		}
		if allow && code != "" {
			t.Fatalf("code=%q on allow", code)
		}
	}
}

func TestNormalizeConsumptionPolicy(t *testing.T) {
	if p, ok := NormalizeConsumptionPolicy(" Refuse "); !ok || p != PolicyRefuse {
		t.Fatal(p, ok)
	}
	if _, ok := NormalizeConsumptionPolicy("fail"); ok {
		t.Fatal("fail must be invalid")
	}
}

func TestRefusalJSONShape(t *testing.T) {
	s := RefusalJSON("sales", "failed")
	for _, want := range []string{`"ok":false`, `"code":"data_contract_failed"`, `"validation_status":"failed"`} {
		if !strings.Contains(s, want) {
			t.Fatalf("missing %s in %s", want, s)
		}
	}
}

func TestSLOSummary(t *testing.T) {
	rules := []any{map[string]any{"type": "freshness", "config": map[string]any{"max_age_hours": 6.0}, "on_violation": "fail"}}
	at := time.Now().Add(-3 * time.Hour)
	s := SLOSummary(rules, "failed", &at)
	claim := s["claim"].(map[string]any)
	if claim["max_age_hours"] != 6.0 || claim["on_violation"] != "fail" {
		t.Fatalf("claim=%v", claim)
	}
	if s["measured"].(map[string]any)["validation_status"] != "failed" {
		t.Fatal("measured")
	}
	if SLOSummary(nil, "unknown", nil)["claim"].(map[string]any)["has_freshness_rule"] != false {
		t.Fatal("no rule")
	}
}

func TestBindRejection(t *testing.T) {
	cases := []struct {
		status, policy string
		gate, reject   bool
	}{
		{"failed", PolicyRefuse, false, true},
		{"failed", PolicyWarn, false, false},
		{"failed", PolicyWarn, true, true},
		{"degraded", PolicyWarn, true, false},
		{"unknown", PolicyRefuse, true, false},
		{"passed", PolicyRefuse, true, false},
	}
	for _, c := range cases {
		if got := BindRejection("dp", c.status, c.policy, c.gate) != ""; got != c.reject {
			t.Fatalf("%s/%s gate=%v: reject=%v want %v", c.status, c.policy, c.gate, got, c.reject)
		}
	}
}
