package ssrf

import (
	"net"
	"testing"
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
