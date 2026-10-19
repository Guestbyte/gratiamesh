package oidc

import "testing"

func TestExtractClaimValues(t *testing.T) {
	raw := map[string]any{
		"groups": []any{"/plataforma/builders", "ops"},
		"roles":  []string{"Gratia.Developer"},
		"realm_access": map[string]any{
			"roles": []any{"offline_access", "builder"},
		},
	}
	g := ExtractClaimValues(raw, "groups")
	if len(g) != 2 || g[0] != "/plataforma/builders" {
		t.Fatalf("groups %#v", g)
	}
	r := ExtractClaimValues(raw, "realm_access.roles")
	if len(r) != 2 || r[1] != "builder" {
		t.Fatalf("realm %#v", r)
	}
	if ExtractClaimValues(raw, "missing") != nil {
		t.Fatal("missing path")
	}
}

func TestParseClaimsEmailVerified(t *testing.T) {
	c := ParseClaims(map[string]any{
		"sub":            "abc",
		"iss":            "https://idp",
		"email":          "a@empresa.es",
		"email_verified": "true",
		"name":           "Ana",
		"groups":         []any{"g1"},
		"roles":          []any{"Gratia.Developer"},
	}, "email", "name", "groups", ExtraConfig{})
	if !c.EmailVerified || c.Email != "a@empresa.es" || c.Subject != "abc" {
		t.Fatalf("%+v", c)
	}
	if len(c.TokenSet("")) != 2 {
		t.Fatalf("tokens %#v", c.TokenSet(""))
	}
	if !ParseClaims(map[string]any{"email_verified": false}, "email", "name", "groups", ExtraConfig{}).EmailVerified == false {
		t.Fatal("false")
	}
}

func TestParseClaimsOverage(t *testing.T) {
	c := ParseClaims(map[string]any{
		"_claim_names": map[string]any{"groups": "src1"},
		"email":        "a@empresa.es",
		"sub":          "x",
	}, "email", "name", "groups", ExtraConfig{})
	if !c.GroupsOverage {
		t.Fatal("expected overage")
	}
}
