package oidc

import (
	"net"
	"testing"
)

func TestIPBlockedMetadataAllowsRFC1918(t *testing.T) {
	blocked := []string{"169.254.169.254", "0.0.0.0", "fe80::1", "100.100.100.200", "fd00:ec2::254", "224.0.0.1"}
	for _, s := range blocked {
		if !ipBlocked(net.ParseIP(s)) {
			t.Fatalf("expected blocked %s", s)
		}
	}
	allowed := []string{"10.0.0.5", "192.168.1.10", "172.16.0.4", "8.8.8.8", "127.0.0.1", "fd00::1"}
	for _, s := range allowed {
		if ipBlocked(net.ParseIP(s)) {
			t.Fatalf("expected allowed %s", s)
		}
	}
}

func TestSafeAuthorizeURL(t *testing.T) {
	if _, err := SafeAuthorizeURL("javascript:alert(1)"); err != ErrInvalidIssuer {
		t.Fatalf("javascript: %v", err)
	}
	if _, err := SafeAuthorizeURL("https://169.254.169.254/oauth/authorize?x=1"); err != ErrInvalidIssuer {
		t.Fatalf("metadata: %v", err)
	}
	ok, err := SafeAuthorizeURL("https://login.microsoftonline.com/tenant/oauth2/v2.0/authorize?client_id=app")
	if err != nil || ok == "" {
		t.Fatal(err)
	}
	t.Setenv("GRATIA_OIDC_ALLOW_HTTP_ISSUER", "1")
	if _, err := SafeAuthorizeURL("http://10.1.2.3:8080/realms/gratia/protocol/openid-connect/auth?state=1"); err != nil {
		t.Fatal(err)
	}
}
