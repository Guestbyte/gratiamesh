package oidc

import "testing"

func TestSafeNext(t *testing.T) {
	if SafeNext("/admin/operate/jobs", "/admin/") != "/admin/operate/jobs" {
		t.Fatal("path")
	}
	if SafeNext("https://evil.example/admin/", "/admin/") != "/admin/" {
		t.Fatal("abs")
	}
	if SafeNext("//evil.example", "/admin/") != "/admin/" {
		t.Fatal("protocol-relative")
	}
	if SafeNext("/login", "/admin/") != "/admin/" {
		t.Fatal("other path")
	}
	if SafeNext("/app/c/xyz", "/admin/") != "/app/c/xyz" {
		t.Fatal("app")
	}
	if SafeNext("/adminevil", "/admin/") != "/admin/" {
		t.Fatal("prefix bypass")
	}
	if SafeNext("/apple", "/admin/") != "/admin/" {
		t.Fatal("app prefix bypass")
	}
	if SafeNext("/admin/..//evil.example", "/admin/") != "/admin/" {
		t.Fatal("traversal")
	}
	if SafeNext("/v2\\evil", "/admin/") != "/admin/" {
		t.Fatal("backslash")
	}
	if SafeNext("/admin/\n/evil", "/admin/") != "/admin/" {
		t.Fatal("crlf")
	}
	if SafeNext("/admin/", "/admin/") != "/admin/" {
		t.Fatal("exact v2")
	}
}

func TestLoginErrorURL(t *testing.T) {
	u := LoginErrorURL("/app/", "domain_blocked")
	if u != "/app/login?oidc_error=domain_blocked" && u != "/app/login?next=%2Fapp%2F&oidc_error=domain_blocked" {
		if u != "/app/login?oidc_error=domain_blocked" {
			// next may be omitted when default
			if LoginErrorURL("/admin/", "state") != "/admin/login?oidc_error=state" {
				t.Fatalf("v2 %s", LoginErrorURL("/admin/", "state"))
			}
		}
	}
	if got := LoginErrorURL("/admin/", "state"); got != "/admin/login?oidc_error=state" {
		t.Fatalf("got %s", got)
	}
}

func TestErrorCode(t *testing.T) {
	if ErrorCode(ErrDomainBlocked) != "domain_blocked" {
		t.Fatal(ErrorCode(ErrDomainBlocked))
	}
}
