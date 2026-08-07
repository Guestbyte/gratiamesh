package handlers

import (
	"encoding/json"
	"testing"
)

func TestOptionalQuotaUnmarshal(t *testing.T) {
	var wrap struct {
		TokenQuota OptionalQuota `json:"token_quota"`
	}
	if err := json.Unmarshal([]byte(`{}`), &wrap); err != nil {
		t.Fatal(err)
	}
	if wrap.TokenQuota.Set {
		t.Fatal("omitted should not set")
	}
	wrap = struct {
		TokenQuota OptionalQuota `json:"token_quota"`
	}{}
	if err := json.Unmarshal([]byte(`{"token_quota":null}`), &wrap); err != nil {
		t.Fatal(err)
	}
	if !wrap.TokenQuota.Set || wrap.TokenQuota.Raw != nil {
		t.Fatalf("null inherit: %+v", wrap.TokenQuota)
	}
	wrap = struct {
		TokenQuota OptionalQuota `json:"token_quota"`
	}{}
	if err := json.Unmarshal([]byte(`{"token_quota":{"limit_tokens":10,"period":"day"}}`), &wrap); err != nil {
		t.Fatal(err)
	}
	if !wrap.TokenQuota.Set || wrap.TokenQuota.Raw == nil {
		t.Fatal("expected custom raw")
	}
}
