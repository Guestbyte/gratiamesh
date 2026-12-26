package ssrf

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestIsBlockedIP(t *testing.T) {
	cases := []struct {
		ip      string
		blocked bool
	}{
		{"127.0.0.1", true},
		{"10.0.0.1", true},
		{"192.168.1.1", true},
		{"172.16.0.1", true},
		{"169.254.169.254", true},
		{"100.64.1.1", true},
		{"8.8.8.8", false},
		{"1.1.1.1", false},
	}
	for _, tc := range cases {
		if got := IsBlockedIP(net.ParseIP(tc.ip)); got != tc.blocked {
			t.Fatalf("%s: blocked=%v want %v", tc.ip, got, tc.blocked)
		}
	}
}

func TestAssertSafeHTTPURL_literals(t *testing.T) {
	for _, raw := range []string{
		"http://127.0.0.1/",
		"http://169.254.169.254/latest/meta-data/",
		"http://10.0.0.5/",
		"http://100.64.0.1/",
		"ftp://example.com/",
		"http://localhost/",
	} {
		if err := AssertSafeHTTPURL(raw); err == nil {
			t.Fatalf("expected error for %s", raw)
		}
	}
}

func TestAssertSafeHost_literal(t *testing.T) {
	if err := AssertSafeHost("127.0.0.1"); err == nil {
		t.Fatal("expected error for 127.0.0.1")
	}
	if err := AssertSafeHost("169.254.169.254"); err == nil {
		t.Fatal("expected error for metadata IP")
	}
	if err := AssertSafeHost("8.8.8.8"); err != nil {
		t.Fatalf("8.8.8.8: %v", err)
	}
}

func TestSafeHTTPClientBlocksPrivateAddressByDefault(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SafeHTTPClient(time.Second).Do(request); err == nil {
		t.Fatal("expected private address to be blocked")
	}
}

func TestSafeDialContextRejectsPrivateTargets(t *testing.T) {
	if _, err := SafeDialContext(context.Background(), "tcp", "127.0.0.1:5432"); err == nil {
		t.Fatal("expected private address to be blocked")
	}
}

func TestSafeHTTPClientAllowsExplicitPrivateHost(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()
	request, err := http.NewRequest(http.MethodGet, server.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	host, _, err := net.SplitHostPort(request.URL.Host)
	if err != nil {
		t.Fatal(err)
	}
	client := SafeHTTPClientWithAllowedPrivateHosts(time.Second, []string{host})
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusNoContent {
		t.Fatalf("status=%d, want 204", response.StatusCode)
	}
}

func TestAssertSafeHostWithAllowedPrivateHosts(t *testing.T) {
	// Private RFC1918 blocked by default, allowed when explicitly listed.
	if err := AssertSafeHostWithAllowedPrivateHosts("10.0.0.5", "5432", nil); err == nil {
		t.Fatal("expected 10.0.0.5 to be blocked without allowlist")
	}
	if err := AssertSafeHostWithAllowedPrivateHosts("10.0.0.5", "5432", []string{"10.0.0.5:5432"}); err != nil {
		t.Fatalf("expected allowlisted 10.0.0.5:5432 to pass, got %v", err)
	}
	if err := AssertSafeHostWithAllowedPrivateHosts("10.0.0.5", "5433", []string{"10.0.0.5:5432"}); err == nil {
		t.Fatal("expected port mismatch 5433 to be blocked")
	}
	// Loopback and metadata remain blocked even if allowlisted.
	for _, ip := range []string{"127.0.0.1", "169.254.169.254", "0.0.0.0"} {
		if err := AssertSafeHostWithAllowedPrivateHosts(ip, "5432", []string{ip, ip + ":5432"}); err == nil {
			t.Fatalf("expected %s to remain blocked even when allowlisted", ip)
		}
	}
	if err := AssertSafeHostWithAllowedPrivateHosts("localhost", "5432", []string{"localhost"}); err == nil {
		t.Fatal("expected localhost to remain blocked even when allowlisted")
	}
}
