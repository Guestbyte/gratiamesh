package oidc

import "testing"

func TestNewPKCE(t *testing.T) {
	a, err := NewPKCE()
	if err != nil {
		t.Fatal(err)
	}
	b, err := NewPKCE()
	if err != nil {
		t.Fatal(err)
	}
	if a.State == b.State || a.Nonce == b.Nonce || a.Verifier == b.Verifier {
		t.Fatal("PKCE values must be unique")
	}
	if a.Challenge == "" || len(a.Verifier) < 32 {
		t.Fatalf("%+v", a)
	}
}

func TestSSOEnabledDefault(t *testing.T) {
	t.Setenv("GRATIA_OIDC_ENABLED", "")
	if !SSOEnabled() {
		t.Fatal("unset should enable")
	}
	t.Setenv("GRATIA_OIDC_ENABLED", "false")
	if SSOEnabled() {
		t.Fatal("false should disable")
	}
}
