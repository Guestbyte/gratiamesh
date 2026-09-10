package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestCookieSecureEnvAndForwardedProto(t *testing.T) {
	t.Setenv("GRATIA_COOKIE_SECURE", "")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Forwarded-Proto", "https")
	if !CookieSecure(req) {
		t.Fatal("expected secure behind X-Forwarded-Proto=https")
	}
	req2 := httptest.NewRequest(http.MethodGet, "/", nil)
	if CookieSecure(req2) {
		t.Fatal("expected insecure without TLS or forwarded proto when env unset")
	}
	t.Setenv("GRATIA_COOKIE_SECURE", "true")
	if !CookieSecure(req2) {
		t.Fatal("env true should force secure")
	}
	t.Setenv("GRATIA_COOKIE_SECURE", "false")
	if CookieSecure(req) {
		t.Fatal("env false should force insecure")
	}
}
