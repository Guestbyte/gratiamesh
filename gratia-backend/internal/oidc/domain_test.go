package oidc

import "testing"

func TestNormalizeEmail(t *testing.T) {
	got, err := NormalizeEmail("  Ana@Empresa.ES ")
	if err != nil {
		t.Fatal(err)
	}
	if got != "ana@empresa.es" {
		t.Fatalf("got %q", got)
	}
	if EmailDomain(got) != "empresa.es" {
		t.Fatalf("domain %q", EmailDomain(got))
	}
	if _, err := NormalizeEmail("nones"); err != ErrEmailMissing {
		t.Fatalf("expected missing, got %v", err)
	}
	if _, err := NormalizeEmail("a@b@c.com"); err != ErrEmailMissing {
		t.Fatalf("expected missing, got %v", err)
	}
}

func TestDomainAllowedExact(t *testing.T) {
	list := []string{"empresa.es", "filial.com"}
	if !DomainAllowed("empresa.es", list) {
		t.Fatal("exact host should match")
	}
	if DomainAllowed("mail.empresa.es", list) {
		t.Fatal("suffix must not match")
	}
	if DomainAllowed("gmail.com", list) {
		t.Fatal("other domain")
	}
}

func TestNormalizeDomainsRejectsWildcards(t *testing.T) {
	if _, err := NormalizeDomains([]string{"*.tld"}); err != ErrInvalidDomain {
		t.Fatalf("wildcard: %v", err)
	}
	if _, err := NormalizeDomains([]string{"1.2.3.4"}); err != ErrInvalidDomain {
		t.Fatalf("ip: %v", err)
	}
	got, err := NormalizeDomains([]string{" @Empresa.ES ", "empresa.es", "filial.com"})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "empresa.es" || got[1] != "filial.com" {
		t.Fatalf("got %#v", got)
	}
}
