package oidc

import (
	"errors"
	"testing"
)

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

func TestRedirectURIPinned(t *testing.T) {
	in := ProviderInput{
		Name:        "keycloak",
		Issuer:      "https://idp.example/realms/gratia",
		ClientID:    "gratiamesh",
		RedirectURI: "https://evil.example/steal",
		JITEnabled:  false,
	}
	if err := NormalizeAndValidate(&in); err != nil {
		t.Fatal(err)
	}
	if in.RedirectURI != CanonicalRedirectURI() {
		t.Fatalf("redirect %s", in.RedirectURI)
	}
}

func TestRejectHTTPAndMetadataIssuers(t *testing.T) {
	base := ProviderInput{Name: "keycloak", ClientID: "gratiamesh", JITEnabled: false}
	for _, iss := range []string{
		"http://idp.example/realms/gratia",
		"https://169.254.169.254/latest",
		"https://metadata.google.internal/",
		"https://localhost/realms/gratia",
		"http://127.0.0.1:8080/realms/gratia",
	} {
		in := base
		in.Issuer = iss
		if err := NormalizeAndValidate(&in); err != ErrInvalidIssuer {
			t.Fatalf("%s: %v", iss, err)
		}
	}
	t.Setenv("GRATIA_OIDC_ALLOW_HTTP_ISSUER", "1")
	lab := base
	lab.Issuer = "http://keycloak:8080/realms/gratia"
	if err := NormalizeAndValidate(&lab); err != nil {
		t.Fatal(err)
	}
	local := base
	local.Issuer = "http://localhost:8080/realms/gratia"
	if err := NormalizeAndValidate(&local); err != ErrInvalidIssuer {
		t.Fatalf("localhost with flag: %v", err)
	}
}

func TestRejectBadClaimAndScope(t *testing.T) {
	in := ProviderInput{
		Name:       "keycloak",
		Issuer:     "https://idp.example/realms/gratia",
		ClientID:   "gratiamesh",
		EmailClaim: "email;drop",
		JITEnabled: false,
	}
	if err := NormalizeAndValidate(&in); !errors.Is(err, ErrInvalidIssuer) {
		t.Fatalf("claim: %v", err)
	}
	in.EmailClaim = "email"
	in.Scopes = "openid <script>"
	if err := NormalizeAndValidate(&in); !errors.Is(err, ErrInvalidIssuer) {
		t.Fatalf("scope: %v", err)
	}
}

func TestNormalizeAndValidateGroupSyncMode(t *testing.T) {
	in := ProviderInput{
		Name:          "keycloak",
		Issuer:        "https://idp.example/realms/gratia",
		ClientID:      "gratiamesh",
		GroupSyncMode: "not-a-mode",
	}
	if err := NormalizeAndValidate(&in); !errors.Is(err, ErrInvalidGroupSyncMode) {
		t.Fatalf("got %v", err)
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
