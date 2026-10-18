package knowledgesvc

import "testing"

func TestValidateMicrosoft365InlineConfig(t *testing.T) {
	cfg := &Microsoft365InlineConfig{
		TenantID:     "a1b2c3d4-e5f6-7890-abcd-ef1234567890",
		ClientID:     "b2c3d4e5-f6a7-8901-bcde-f12345678901",
		ClientSecret: "secret",
		SiteHostname: "https://empresa.sharepoint.com/",
		SitePath:     "sites/hr",
	}
	if err := ValidateMicrosoft365InlineConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.SiteHostname != "empresa.sharepoint.com" {
		t.Fatalf("hostname: %q", cfg.SiteHostname)
	}
	if cfg.SitePath != "/sites/hr" {
		t.Fatalf("site path: %q", cfg.SitePath)
	}
}

func TestMatchMicrosoft365FilePattern(t *testing.T) {
	if !MatchMicrosoft365FilePattern("doc.pdf", "*.pdf") {
		t.Fatal("expected pdf match")
	}
	if MatchMicrosoft365FilePattern("doc.txt", "*.pdf") {
		t.Fatal("expected no match")
	}
	if !MatchMicrosoft365FilePattern("anything.bin", "*") {
		t.Fatal("expected star match")
	}
}

func TestIsSyncableMicrosoft365Item(t *testing.T) {
	if !IsSyncableMicrosoft365Item("readme.md", "") {
		t.Fatal("md extension")
	}
	if !IsSyncableMicrosoft365Item("file", "application/pdf") {
		t.Fatal("pdf mime")
	}
}
