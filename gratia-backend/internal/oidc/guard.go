package oidc

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// AllowHTTPIssuer is a lab switch. Production issuers stay https.
// GRATIA_OIDC_ALLOW_HTTP_ISSUER=1|true|yes|on permits http (Keycloak without TLS).
// Link-local, metadata, and the localhost hostname stay blocked either way.
func AllowHTTPIssuer() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("GRATIA_OIDC_ALLOW_HTTP_ISSUER"))) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

// CanonicalRedirectURI is the only ACS this instance will send or accept.
func CanonicalRedirectURI() string { return DefaultRedirectURI() }

var (
	claimNameRe  = regexp.MustCompile(`^[A-Za-z0-9_.]{1,64}$`)
	scopeTokenRe = regexp.MustCompile(`^[A-Za-z0-9_.:/+-]{1,64}$`)

	errBlockedTarget = errors.New("oidc: blocked address")
)

// ValidClaimName reports whether a configured claim path is a single dotted token.
func ValidClaimName(name string) bool {
	return claimNameRe.MatchString(strings.TrimSpace(name))
}

func safeClaim(name, fallback string) string {
	name = strings.TrimSpace(name)
	if claimNameRe.MatchString(name) {
		return name
	}
	return fallback
}

// SanitizeText drops ASCII controls and caps rune length.
func SanitizeText(s string, max int) string {
	s = strings.TrimSpace(s)
	if max <= 0 {
		return ""
	}
	var b strings.Builder
	n := 0
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			continue
		}
		if n >= max {
			break
		}
		b.WriteRune(r)
		n++
	}
	return strings.TrimSpace(b.String())
}

func blockedHostname(host string) bool {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
	switch h {
	case "localhost", "localhost.localdomain", "metadata", "metadata.google.internal":
		return true
	}
	return strings.HasSuffix(h, ".localhost") || strings.HasSuffix(h, ".metadata.google.internal")
}

func ipBlocked(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsUnspecified() || ip.IsMulticast() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() {
		return true
	}
	if v4 := ip.To4(); v4 != nil {
		if v4[0] == 0 {
			return true
		}
		// Alibaba Cloud metadata (not link-local).
		if v4[0] == 100 && v4[1] == 100 && v4[2] == 100 && v4[3] == 200 {
			return true
		}
	}
	if ip.Equal(net.ParseIP("fd00:ec2::254")) {
		return true
	}
	return false
}

func validateFetchURL(u *url.URL, allowQuery bool) error {
	if u == nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return ErrInvalidIssuer
	}
	if !allowQuery && u.RawQuery != "" {
		return ErrInvalidIssuer
	}
	switch u.Scheme {
	case "https":
	case "http":
		if !AllowHTTPIssuer() {
			return ErrInvalidIssuer
		}
	default:
		return ErrInvalidIssuer
	}
	host := u.Hostname()
	if host == "" || blockedHostname(host) {
		return ErrInvalidIssuer
	}
	if ip := net.ParseIP(host); ip != nil && ipBlocked(ip) {
		return ErrInvalidIssuer
	}
	return nil
}

// ValidateIssuerURL rejects cleartext, userinfo, and metadata/link-local issuers.
func ValidateIssuerURL(raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ErrInvalidIssuer
	}
	return validateFetchURL(u, false)
}

// SafeAuthorizeURL accepts the IdP authorize URL before a browser 302.
// The host may differ from the issuer (Entra). Scheme, userinfo, and blocked addresses still apply.
func SafeAuthorizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.ContainsAny(raw, "\\\r\n") {
		return "", ErrInvalidIssuer
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", ErrInvalidIssuer
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", ErrInvalidIssuer
	}
	if err := validateFetchURL(u, true); err != nil {
		return "", err
	}
	return raw, nil
}

func normalizeScopes(s string) (string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return "openid email profile", nil
	}
	fields := strings.Fields(s)
	if len(fields) == 0 || len(fields) > 16 {
		return "", ErrInvalidIssuer
	}
	for _, f := range fields {
		if !scopeTokenRe.MatchString(f) {
			return "", ErrInvalidIssuer
		}
	}
	return strings.Join(fields, " "), nil
}

func validClientID(s string) bool {
	if s == "" || len(s) > 200 {
		return false
	}
	for _, r := range s {
		if r <= 0x20 || r == 0x7f || r == '"' || r == '\'' || r == '\\' || r == '<' || r == '>' {
			return false
		}
	}
	return true
}

func pinDialContext(ctx context.Context, network, addr string) (net.Conn, error) {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return nil, errBlockedTarget
	}
	if blockedHostname(host) {
		return nil, errBlockedTarget
	}
	var ip net.IP
	if parsed := net.ParseIP(host); parsed != nil {
		ip = parsed
	} else {
		ips, lerr := net.DefaultResolver.LookupIPAddr(ctx, host)
		if lerr != nil {
			return nil, errBlockedTarget
		}
		for _, cand := range ips {
			if cand.IP != nil && !ipBlocked(cand.IP) {
				ip = cand.IP
				break
			}
		}
	}
	if ip == nil || ipBlocked(ip) {
		return nil, errBlockedTarget
	}
	d := &net.Dialer{Timeout: 5 * time.Second}
	return d.DialContext(ctx, network, net.JoinHostPort(ip.String(), port))
}

func newDiscoveryClient() *http.Client {
	tr := &http.Transport{
		Proxy:                 nil,
		DialContext:           pinDialContext,
		ResponseHeaderTimeout: 10 * time.Second,
		TLSHandshakeTimeout:   5 * time.Second,
		IdleConnTimeout:       30 * time.Second,
		MaxIdleConns:          8,
	}
	return &http.Client{
		Timeout:   10 * time.Second,
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return errBlockedTarget
			}
			if err := validateFetchURL(req.URL, true); err != nil {
				return errBlockedTarget
			}
			return nil
		},
	}
}

// discoveryHTTP is the only client used for IdP discovery, JWKS, and token exchange.
var discoveryHTTP = newDiscoveryClient()
