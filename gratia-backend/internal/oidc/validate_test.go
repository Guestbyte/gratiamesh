package oidc

import "testing"

func TestValidateDefaultRoleDenylist(t *testing.T) {
	if err := ValidateDefaultRole("operator"); err != nil {
		t.Fatal(err)
	}
	if err := ValidateDefaultRole("admin"); err != ErrDefaultRole {
		t.Fatalf("admin: %v", err)
	}
	if err := ValidateDefaultRole("superadmin"); err != ErrDefaultRole {
		t.Fatalf("superadmin: %v", err)
	}
}

func TestNormalizeAndValidateJITRequiresDomains(t *testing.T) {
	in := ProviderInput{
		Name:       "keycloak",
		Issuer:     "https://idp.example/realms/gratia",
		ClientID:   "gratiamesh",
		JITEnabled: true,
		Enabled:    true,
	}
	if err := NormalizeAndValidate(&in); err != ErrJITDomains {
		t.Fatalf("got %v", err)
	}
	in.AllowedEmailDomains = []string{"empresa.es"}
	if err := NormalizeAndValidate(&in); err != nil {
		t.Fatal(err)
	}
	if in.DefaultRole != "operator" || in.GroupSyncMode != "groups_and_roles" {
		t.Fatalf("%+v", in)
	}
}

func TestHRDConflict(t *testing.T) {
	hit := HRDConflict("entra", []string{"contoso.com"}, []struct {
		Name    string
		Enabled bool
		Domains []string
	}{
		{Name: "keycloak", Enabled: true, Domains: []string{"contoso.com"}},
	})
	if hit != "contoso.com" {
		t.Fatalf("hit %q", hit)
	}
}
