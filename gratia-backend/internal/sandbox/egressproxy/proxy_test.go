package egressproxy

import (
	"bufio"
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

type fakeResolver struct {
	fn func(host string) ([]net.IPAddr, error)
}

func (f fakeResolver) LookupIPAddr(_ context.Context, host string) ([]net.IPAddr, error) {
	return f.fn(host)
}

func TestNormalizeAndMatchAllowlist(t *testing.T) {
	norm, err := NormalizeAllowlist([]string{" PyPI.org ", "*.githubusercontent.com", "pypi.org."})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(norm) != 2 {
		t.Fatalf("expected 2 unique entries, got %v", norm)
	}
	if !MatchDomain("pypi.org", norm) {
		t.Fatal("expected exact match for pypi.org")
	}
	if !MatchDomain("objects.githubusercontent.com", norm) || !MatchDomain("a.b.githubusercontent.com", norm) {
		t.Fatal("expected wildcard match for subdomain")
	}
	if MatchDomain("githubusercontent.com", norm) {
		t.Fatal("wildcard must not match bare apex")
	}
	if MatchDomain("evilgithubusercontent.com", norm) {
		t.Fatal("wildcard must not match suffix without dot")
	}
	if MatchDomain("example.com", norm) {
		t.Fatal("unexpected match for example.com")
	}
	for _, bad := range []string{"*", "*.*", "1.2.3.4", "https://pypi.org", "pypi.org/simple", "foo.*.com", "localhost"} {
		if _, err := NormalizeAllowlist([]string{bad}); err == nil {
			t.Fatalf("expected error for invalid pattern %q", bad)
		}
	}
}

func TestProxy_DeniedDomainAndPrivateIPAndRebinding(t *testing.T) {
	srv, err := NewServer([]string{"allowed.example", "*.sub.example"})
	if err != nil {
		t.Fatal(err)
	}

	var calls atomic.Int32
	srv.Resolver = fakeResolver{fn: func(host string) ([]net.IPAddr, error) {
		switch host {
		case "private.sub.example":
			return []net.IPAddr{{IP: net.ParseIP("10.0.0.5")}}, nil
		case "meta.sub.example":
			return []net.IPAddr{{IP: net.ParseIP("169.254.169.254")}}, nil
		case "rebind.sub.example":
			// First lookup returns a public IP + private IP together -> must deny.
			if calls.Add(1) == 1 {
				return []net.IPAddr{
					{IP: net.ParseIP("93.184.216.34")},
					{IP: net.ParseIP("127.0.0.1")},
				}, nil
			}
			// Second lookup returns private IP -> must deny.
			return []net.IPAddr{{IP: net.ParseIP("192.168.1.10")}}, nil
		default:
			return nil, errors.New("nxdomain")
		}
	}}

	ts := httptest.NewServer(srv)
	defer ts.Close()

	sendConnect := func(target string) *http.Response {
		conn, err := net.Dial("tcp", ts.Listener.Addr().String())
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		_, _ = conn.Write([]byte("CONNECT " + target + " HTTP/1.1\r\nHost: " + target + "\r\n\r\n"))
		resp, err := http.ReadResponse(bufio.NewReader(conn), &http.Request{Method: http.MethodConnect})
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// 1. Domain not in allowlist -> 403 domain_not_allowed
	r := sendConnect("example.com:443")
	if r.StatusCode != http.StatusForbidden || r.Header.Get("X-Gratia-Egress-Denied") != "domain_not_allowed" {
		t.Fatalf("expected 403 domain_not_allowed, got %d (%s)", r.StatusCode, r.Header.Get("X-Gratia-Egress-Denied"))
	}

	// 2. Disallowed port -> 403 port_not_allowed
	r = sendConnect("allowed.example:22")
	if r.StatusCode != http.StatusForbidden || r.Header.Get("X-Gratia-Egress-Denied") != "port_not_allowed" {
		t.Fatalf("expected 403 port_not_allowed, got %d (%s)", r.StatusCode, r.Header.Get("X-Gratia-Egress-Denied"))
	}

	// 3. IP literal -> 403 ip_literal_not_allowed
	r = sendConnect("1.1.1.1:443")
	if r.StatusCode != http.StatusForbidden || r.Header.Get("X-Gratia-Egress-Denied") != "ip_literal_not_allowed" {
		t.Fatalf("expected 403 ip_literal_not_allowed, got %d (%s)", r.StatusCode, r.Header.Get("X-Gratia-Egress-Denied"))
	}

	// 4. Allowed wildcard domain resolving to RFC1918 private IP -> 403 blocked_ip
	r = sendConnect("private.sub.example:443")
	if r.StatusCode != http.StatusForbidden || r.Header.Get("X-Gratia-Egress-Denied") != "blocked_ip" {
		t.Fatalf("expected 403 blocked_ip for private IP, got %d (%s)", r.StatusCode, r.Header.Get("X-Gratia-Egress-Denied"))
	}

	// 5. Cloud metadata IP -> 403 blocked_ip
	r = sendConnect("meta.sub.example:443")
	if r.StatusCode != http.StatusForbidden || r.Header.Get("X-Gratia-Egress-Denied") != "blocked_ip" {
		t.Fatalf("expected 403 blocked_ip for metadata IP, got %d (%s)", r.StatusCode, r.Header.Get("X-Gratia-Egress-Denied"))
	}

	// 6. DNS rebinding / mixed public+private answer -> 403 blocked_ip
	r = sendConnect("rebind.sub.example:443")
	if r.StatusCode != http.StatusForbidden || r.Header.Get("X-Gratia-Egress-Denied") != "blocked_ip" {
		t.Fatalf("expected 403 blocked_ip for mixed rebind answer, got %d (%s)", r.StatusCode, r.Header.Get("X-Gratia-Egress-Denied"))
	}
	r = sendConnect("rebind.sub.example:443")
	if r.StatusCode != http.StatusForbidden || r.Header.Get("X-Gratia-Egress-Denied") != "blocked_ip" {
		t.Fatalf("expected 403 blocked_ip for second rebind answer, got %d (%s)", r.StatusCode, r.Header.Get("X-Gratia-Egress-Denied"))
	}

	evs := srv.DrainEvents()
	if len(evs) != 7 {
		t.Fatalf("expected 7 audit events, got %d", len(evs))
	}
	for _, ev := range evs {
		if ev.Allowed {
			t.Fatalf("expected all events denied, got allowed for %s", ev.Host)
		}
		if strings.Contains(ev.Host, "/") {
			t.Fatalf("event host must not contain paths: %s", ev.Host)
		}
	}
}

func TestControlHandler_AuthAndUpdate(t *testing.T) {
	srv, _ := NewServer([]string{"pypi.org"})
	ts := httptest.NewServer(srv.ControlHandler("secret-tok"))
	defer ts.Close()

	// Unauthenticated PUT -> 401
	req, _ := http.NewRequest(http.MethodPut, ts.URL+"/v1/allowlist", strings.NewReader(`{"domains":["github.com"]}`))
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", resp.StatusCode)
	}

	// Authenticated PUT via Client -> 200 and allowlist updated
	cli := &Client{BaseURL: ts.URL, Token: "secret-tok", HTTP: http.DefaultClient}
	if err := cli.SyncAllowlist(context.Background(), []string{"github.com", "*.githubusercontent.com"}); err != nil {
		t.Fatalf("SyncAllowlist: %v", err)
	}
	got := srv.Allowlist()
	if len(got) != 2 || got[0] != "github.com" {
		t.Fatalf("unexpected allowlist after sync: %v", got)
	}
}

func TestResolveAndPin_AllowsPublicDomain(t *testing.T) {
	srv, err := NewServer([]string{"pypi.org", "*.pythonhosted.org"})
	if err != nil {
		t.Fatal(err)
	}
	var calls atomic.Int32
	srv.Resolver = fakeResolver{fn: func(host string) ([]net.IPAddr, error) {
		if calls.Add(1) == 1 {
			return []net.IPAddr{{IP: net.ParseIP("151.101.0.223")}}, nil
		}
		// Subsequent lookup would return private IP (rebinding), proving caller must use pinned IP.
		return []net.IPAddr{{IP: net.ParseIP("127.0.0.1")}}, nil
	}}
	pinned, reason, err := srv.resolveAndPin(context.Background(), "pypi.org", "443")
	if err != nil {
		t.Fatalf("expected allowed, got err=%v reason=%s", err, reason)
	}
	if pinned != "151.101.0.223:443" || reason != "allowed" {
		t.Fatalf("expected pinned 151.101.0.223:443, got %s (%s)", pinned, reason)
	}
	if calls.Load() != 1 {
		t.Fatalf("expected exactly 1 DNS lookup, got %d", calls.Load())
	}
}
