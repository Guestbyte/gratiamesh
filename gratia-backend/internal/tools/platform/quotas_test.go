package platform

import (
	"encoding/json"
	"testing"
)

func TestOptionalJSONOmitVsNullVsValue(t *testing.T) {
	var wrap struct {
		TokenQuota optionalJSON `json:"token_quota"`
	}
	if err := json.Unmarshal([]byte(`{}`), &wrap); err != nil {
		t.Fatal(err)
	}
	if wrap.TokenQuota.Set {
		t.Fatal("omitted should not set")
	}

	wrap = struct {
		TokenQuota optionalJSON `json:"token_quota"`
	}{}
	if err := json.Unmarshal([]byte(`{"token_quota":null}`), &wrap); err != nil {
		t.Fatal(err)
	}
	if !wrap.TokenQuota.Set || wrap.TokenQuota.Raw != nil {
		t.Fatalf("null inherit: %+v", wrap.TokenQuota)
	}

	wrap = struct {
		TokenQuota optionalJSON `json:"token_quota"`
	}{}
	if err := json.Unmarshal([]byte(`{"token_quota":{"limit_tokens":1000,"period":"day"}}`), &wrap); err != nil {
		t.Fatal(err)
	}
	if !wrap.TokenQuota.Set || len(wrap.TokenQuota.Raw) == 0 {
		t.Fatal("expected raw quota")
	}
}

func TestEncodeTokenQuotaForStore(t *testing.T) {
	raw, err := encodeTokenQuotaForStore(json.RawMessage(`{"limit_tokens":5000,"period":"day"}`), "Europe/Madrid")
	if err != nil {
		t.Fatal(err)
	}
	var spec map[string]any
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	if int(spec["limit_tokens"].(float64)) != 5000 {
		t.Fatalf("%v", spec)
	}
	if spec["timezone"] != "Europe/Madrid" {
		t.Fatalf("tz=%v", spec["timezone"])
	}

	cleared, err := encodeTokenQuotaForStore(nil, "UTC")
	if err != nil || cleared != nil {
		t.Fatalf("nil → inherit: %v %v", cleared, err)
	}
	unlimited, err := encodeTokenQuotaForStore(json.RawMessage(`{"limit_tokens":0}`), "UTC")
	if err != nil {
		t.Fatal(err)
	}
	var u map[string]any
	if err := json.Unmarshal(unlimited, &u); err != nil {
		t.Fatal(err)
	}
	if int(u["limit_tokens"].(float64)) != 0 {
		t.Fatalf("%v", u)
	}
}

func TestEncodeRunBudgetForStore(t *testing.T) {
	raw, err := encodeRunBudgetForStore(json.RawMessage(`{"max_tokens_per_run":10000,"max_llm_calls":8}`))
	if err != nil {
		t.Fatal(err)
	}
	var b map[string]any
	if err := json.Unmarshal(raw, &b); err != nil {
		t.Fatal(err)
	}
	if int(b["max_tokens_per_run"].(float64)) != 10000 {
		t.Fatalf("%v", b)
	}
	cleared, err := encodeRunBudgetForStore(nil)
	if err != nil || cleared != nil {
		t.Fatalf("nil clear: %v %v", cleared, err)
	}
}

func TestApplyOptionalTokenQuotaKeepsExisting(t *testing.T) {
	existing := []byte(`{"limit_tokens":1,"period":"day","timezone":"UTC"}`)
	got, err := applyOptionalTokenQuota(existing, optionalJSON{}, "UTC")
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(existing) {
		t.Fatalf("got %s", got)
	}
	cleared, err := applyOptionalTokenQuota(existing, optionalJSON{Set: true, Raw: nil}, "UTC")
	if err != nil || cleared != nil {
		t.Fatalf("clear: %v %v", cleared, err)
	}
}
