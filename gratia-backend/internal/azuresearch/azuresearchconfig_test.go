package azuresearch

import "testing"

func TestValidateAzureSearchInlineConfig_indexAPIKey(t *testing.T) {
	cfg := &AzureSearchInlineConfig{
		Mode:          AzureSearchModeIndex,
		Endpoint:      "https://svc.search.windows.net",
		IndexName:     "docs",
		AuthType:      AzureSearchAuthAPIKey,
		APIKey:        "secret",
		ContentFields: []string{"body"},
	}
	if err := ValidateAzureSearchInlineConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.IDField != "id" || cfg.TitleField != "title" {
		t.Fatalf("defaults: id=%s title=%s", cfg.IDField, cfg.TitleField)
	}
}
