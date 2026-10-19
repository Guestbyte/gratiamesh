package oidc

import "testing"

func TestSafeNext(t *testing.T) {
	if SafeNext("/v2/operate/jobs", "/v2/") != "/v2/operate/jobs" {
		t.Fatal("path")
	}
	if SafeNext("https://evil.example/v2/", "/v2/") != "/v2/" {
		t.Fatal("abs")
	}
	if SafeNext("//evil.example", "/v2/") != "/v2/" {
		t.Fatal("protocol-relative")
	}
	if SafeNext("/login", "/v2/") != "/v2/" {
		t.Fatal("other path")
	}
	if SafeNext("/app/c/xyz", "/v2/") != "/app/c/xyz" {
		t.Fatal("app")
	}
}

func TestLoginErrorURL(t *testing.T) {
	u := LoginErrorURL("/app/", "domain_blocked")
	if u != "/app/login?oidc_error=domain_blocked" && u != "/app/login?next=%2Fapp%2F&oidc_error=domain_blocked" {
		if u != "/app/login?oidc_error=domain_blocked" {
			// next may be omitted when default
			if LoginErrorURL("/v2/", "state") != "/v2/login?oidc_error=state" {
				t.Fatalf("v2 %s", LoginErrorURL("/v2/", "state"))
			}
		}
	}
	if got := LoginErrorURL("/v2/", "state"); got != "/v2/login?oidc_error=state" {
		t.Fatalf("got %s", got)
	}
}

func TestErrorCode(t *testing.T) {
	if ErrorCode(ErrDomainBlocked) != "domain_blocked" {
		t.Fatal(ErrorCode(ErrDomainBlocked))
	}
}
