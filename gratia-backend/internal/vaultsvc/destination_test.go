package vaultsvc_test

import (
	"testing"

	"gratia/internal/vaultsvc"
)

func TestValidateAndMatchDestination(t *testing.T) {
	d := vaultsvc.DestinationPolicy{
		Origins:    []string{"https://api.stripe.com"},
		Methods:    []string{"POST", "GET"},
		PathPrefix: []string{"/v1/"},
	}
	if err := vaultsvc.ValidateDestination(d); err != nil {
		t.Fatal(err)
	}
	empty := vaultsvc.DestinationPolicy{}
	if err := vaultsvc.ValidateDestination(empty); err == nil {
		t.Fatal("expected empty deny")
	}
	if err := vaultsvc.MatchDestination(d, "POST", "https://api.stripe.com/v1/charges"); err != nil {
		t.Fatal(err)
	}
	if err := vaultsvc.MatchDestination(d, "POST", "https://evil.example/v1/charges"); err == nil {
		t.Fatal("expected host deny")
	}
	if err := vaultsvc.MatchDestination(d, "POST", "http://api.stripe.com/v1/charges"); err == nil {
		t.Fatal("expected http deny")
	}
}
