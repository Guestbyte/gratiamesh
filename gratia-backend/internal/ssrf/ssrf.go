// Package ssrf provides a shared policy against server-side request forgery
// for user-influenced outbound HTTP(S) fetches and host dials.
package ssrf

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var (
	cgnatPrefix = netip.MustParsePrefix("100.64.0.0/10")
)

// AssertSafeHTTPURL rejects non-http(s) URLs and hosts that resolve to
// loopback, link-local, private, CGNAT, or cloud metadata ranges.
func AssertSafeHTTPURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("missing host")
	}
	return AssertSafeHost(host)
}

// AssertSafeHost blocks dialing hosts that resolve to unsafe IPs (or are
// literal unsafe addresses / localhost names).
func AssertSafeHost(host string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Errorf("missing host")
	}
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") || lower == "0.0.0.0" || lower == "::" || lower == "[::]" {
		return fmt.Errorf("blocked host %q", host)
	}

	if ip := net.ParseIP(host); ip != nil {
		if IsBlockedIP(ip) {
			return fmt.Errorf("blocked IP %s", ip.String())
		}
		return nil
	}

	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("DNS lookup failed: %w", err)
	}
	if len(ips) == 0 {
		return fmt.Errorf("DNS lookup returned no addresses for %q", host)
	}
	for _, ip := range ips {
		if IsBlockedIP(ip) {
			return fmt.Errorf("blocked IP %s for host %q", ip.String(), host)
		}
	}
	return nil
}

// IsBlockedIP reports whether an IP must not be dialed for user-influenced fetches.
func IsBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsPrivate() || ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
		addr, ok := netip.AddrFromSlice(ip4)
		if ok && cgnatPrefix.Contains(addr) {
			return true
		}
	}
	return false
}

// SafeHTTPClient returns an HTTP client that re-checks redirects and dials
// only after pinning a resolved public IP (mitigates DNS rebinding).
func SafeHTTPClient(timeout time.Duration) *http.Client {
	return safeHTTPClient(timeout, nil)
}

// SafeHTTPClientWithAllowedPrivateHosts is for explicit operator-trusted
// private endpoints. Each entry is an exact hostname or exact host:port; DNS
// is still resolved and pinned before dialing, and redirects are rechecked.
func SafeHTTPClientWithAllowedPrivateHosts(timeout time.Duration, endpoints []string) *http.Client {
	return safeHTTPClient(timeout, normalizeAllowedEndpoints(endpoints))
}

func safeHTTPClient(timeout time.Duration, allowed map[string]map[string]struct{}) *http.Client {
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	base, ok := http.DefaultTransport.(*http.Transport)
	var transport *http.Transport
	if ok {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.Proxy = nil // ambient proxies bypass direct-host SSRF checks.
	transport.DialContext = pinnedSafeDialContextWithAllowedHosts((&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext, allowed)

	return &http.Client{
		Timeout:   timeout,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects")
			}
			if err := assertSafeHTTPURLWithAllowedHosts(req.URL, allowed); err != nil {
				return err
			}
			return nil
		},
	}
}

func normalizeAllowedEndpoints(endpoints []string) map[string]map[string]struct{} {
	out := make(map[string]map[string]struct{})
	for _, endpoint := range endpoints {
		host := strings.TrimSpace(endpoint)
		port := ""
		if parsedHost, parsedPort, err := net.SplitHostPort(host); err == nil {
			host, port = parsedHost, parsedPort
		}
		host = normalizeHost(host)
		if host == "" {
			continue
		}
		if out[host] == nil {
			out[host] = make(map[string]struct{})
		}
		out[host][port] = struct{}{}
	}
	return out
}

func normalizeHost(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	return strings.TrimSuffix(strings.TrimPrefix(strings.TrimSuffix(host, "]"), "["), ".")
}

func allowedPrivateEndpoint(host, port string, allowed map[string]map[string]struct{}) bool {
	ports, ok := allowed[normalizeHost(host)]
	if !ok {
		return false
	}
	if _, ok := ports[port]; ok {
		return true
	}
	_, anyPort := ports[""]
	return anyPort
}

func assertSafeHTTPURLWithAllowedHosts(u *url.URL, allowed map[string]map[string]struct{}) error {
	if u == nil || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" {
		return fmt.Errorf("invalid or unsupported HTTP URL")
	}
	if allowedPrivateEndpoint(u.Hostname(), u.Port(), allowed) {
		return nil
	}
	return AssertSafeHTTPURL(u.String())
}

type dialContextFunc func(ctx context.Context, network, addr string) (net.Conn, error)

// SafeDialContext resolves and pins a public IP for one outbound TCP dial.
func SafeDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	return pinnedSafeDialContext(nil)(ctx, network, addr)
}

func pinnedSafeDialContext(fallback dialContextFunc) dialContextFunc {
	return pinnedSafeDialContextWithAllowedHosts(fallback, nil)
}

func pinnedSafeDialContextWithAllowedHosts(fallback dialContextFunc, allowed map[string]map[string]struct{}) dialContextFunc {
	base := fallback
	if base == nil {
		d := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
		base = d.DialContext
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		allowPrivate := allowedPrivateEndpoint(host, port, allowed)
		if !allowPrivate {
			if err := AssertSafeHost(host); err != nil {
				return nil, err
			}
		}
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("DNS lookup failed: %w", err)
		}
		var dialErr error
		for _, ipa := range ips {
			if !allowPrivate && IsBlockedIP(ipa.IP) {
				dialErr = fmt.Errorf("blocked IP %s for host %q", ipa.IP.String(), host)
				continue
			}
			conn, err := base(ctx, network, net.JoinHostPort(ipa.IP.String(), port))
			if err != nil {
				dialErr = err
				continue
			}
			return conn, nil
		}
		if dialErr != nil {
			return nil, dialErr
		}
		return nil, fmt.Errorf("no safe address for host %q", host)
	}
}

// IsAlwaysBlockedIP reports IPs that are never safe to dial for datasource
// connections even when the hostname is in an explicit private-host allowlist:
// loopback, link-local, cloud metadata (169.254.x.x), and unspecified.
func IsAlwaysBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil && ip4[0] == 169 && ip4[1] == 254 {
		return true
	}
	return false
}

// AssertSafeHostWithAllowedPrivateHosts validates host[:port] allowing RFC1918/CGNAT
// private IPs only when host (or host:port) is explicitly listed in endpoints.
// Loopback, link-local, metadata, and unspecified addresses remain blocked.
func AssertSafeHostWithAllowedPrivateHosts(host, port string, endpoints []string) error {
	host = strings.TrimSpace(host)
	if host == "" {
		return fmt.Errorf("missing host")
	}
	if h, p, err := net.SplitHostPort(host); err == nil {
		host = h
		if port == "" {
			port = p
		}
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") || lower == "0.0.0.0" || lower == "::" || lower == "[::]" {
		return fmt.Errorf("blocked host %q", host)
	}
	allowed := normalizeAllowedEndpoints(endpoints)
	allowPrivate := allowedPrivateEndpoint(host, port, allowed)
	checkIP := func(ip net.IP) error {
		if allowPrivate {
			if IsAlwaysBlockedIP(ip) {
				return fmt.Errorf("blocked IP %s for host %q", ip.String(), host)
			}
			return nil
		}
		if IsBlockedIP(ip) {
			return fmt.Errorf("blocked IP %s for host %q", ip.String(), host)
		}
		return nil
	}
	if ip := net.ParseIP(host); ip != nil {
		return checkIP(ip)
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("DNS lookup failed: %w", err)
	}
	if len(ips) == 0 {
		return fmt.Errorf("DNS lookup returned no addresses for %q", host)
	}
	for _, ip := range ips {
		if err := checkIP(ip); err != nil {
			return err
		}
	}
	return nil
}

// SafeDialContextWithAllowedPrivateHosts returns a dialer that resolves and pins
// IPs per dial, permitting RFC1918/CGNAT private IPs only for endpoints listed in
// endpoints while still blocking loopback, link-local, metadata, and unspecified IPs.
func SafeDialContextWithAllowedPrivateHosts(endpoints []string) func(ctx context.Context, network, addr string) (net.Conn, error) {
	allowed := normalizeAllowedEndpoints(endpoints)
	base := (&net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}).DialContext
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		lower := strings.ToLower(strings.TrimSpace(host))
		if lower == "localhost" || strings.HasSuffix(lower, ".localhost") || lower == "0.0.0.0" || lower == "::" || lower == "[::]" {
			return nil, fmt.Errorf("blocked host %q", host)
		}
		allowPrivate := allowedPrivateEndpoint(host, port, allowed)
		ips, err := net.DefaultResolver.LookupIPAddr(ctx, host)
		if err != nil {
			return nil, fmt.Errorf("DNS lookup failed: %w", err)
		}
		var dialErr error
		for _, ipa := range ips {
			if allowPrivate {
				if IsAlwaysBlockedIP(ipa.IP) {
					dialErr = fmt.Errorf("blocked IP %s for host %q", ipa.IP.String(), host)
					continue
				}
			} else if IsBlockedIP(ipa.IP) {
				dialErr = fmt.Errorf("blocked IP %s for host %q", ipa.IP.String(), host)
				continue
			}
			conn, err := base(ctx, network, net.JoinHostPort(ipa.IP.String(), port))
			if err != nil {
				dialErr = err
				continue
			}
			return conn, nil
		}
		if dialErr != nil {
			return nil, dialErr
		}
		return nil, fmt.Errorf("no safe address for host %q", host)
	}
}
