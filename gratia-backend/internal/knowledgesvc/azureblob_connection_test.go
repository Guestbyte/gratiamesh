package knowledgesvc

import (
	"encoding/json"
	"testing"
)

func TestParseAzureBlobInlineConfig_accountKey(t *testing.T) {
	raw, err := json.Marshal(map[string]string{
		"account_url":  "https://acct.blob.core.windows.net",
		"container":    "docs",
		"auth_type":    "account_key",
		"account_key":  "ZmFrZQ==",
		"path_prefix":  "inbound/",
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := ParseAzureBlobInlineConfig(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if cfg.Container != "docs" || cfg.AuthType != AzureBlobAuthAccountKey {
		t.Fatalf("cfg: %+v", cfg)
	}
	if cfg.PathPrefix != "inbound/" {
		t.Fatalf("prefix: %q", cfg.PathPrefix)
	}
}

func TestParseAzureBlobInlineConfig_clientSecret(t *testing.T) {
	raw, err := json.Marshal(map[string]string{
		"account_url":   "https://acct.blob.core.windows.net",
		"container":     "c",
		"auth_type":     "client_secret",
		"tenant_id":     "tid",
		"client_id":     "cid",
		"client_secret": "sec",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ParseAzureBlobInlineConfig(raw); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateAzureBlobCreateInput_datasource(t *testing.T) {
	ds := "550e8400-e29b-41d4-a716-446655440000"
	mode, id, inline, err := ValidateAzureBlobCreateInput("external_datasource", ds, nil)
	if err != nil {
		t.Fatalf("err: %v", err)
	}
	if mode.String != "external_datasource" || !id.Valid || len(inline) != 0 {
		t.Fatalf("mode=%+v id=%+v inline=%q", mode, id, inline)
	}
}

func TestValidateAzureBlobCreateInput_rejectsBadAuth(t *testing.T) {
	raw, _ := json.Marshal(map[string]string{
		"account_url": "https://x.blob.core.windows.net",
		"container":   "c",
		"auth_type":   "account_key",
	})
	_, _, _, err := ValidateAzureBlobCreateInput("external_inline", "", raw)
	if err == nil {
		t.Fatal("expected missing account_key error")
	}
}