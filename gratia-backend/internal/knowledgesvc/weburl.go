package knowledgesvc

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

func CanonicalWebURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", fmt.Errorf("empty URL")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("invalid URL: %w", err)
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", fmt.Errorf("URL scheme must be http or https")
	}
	if u.Host == "" {
		return "", fmt.Errorf("URL host required")
	}
	u.Fragment = ""
	u.Host = strings.ToLower(u.Host)
	if u.Path == "" {
		u.Path = "/"
	}
	u.Path = strings.TrimSuffix(u.Path, "/")
	if u.Path == "" {
		u.Path = "/"
	}
	return u.String(), nil
}

func hostFromURL(raw string) (string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", err
	}
	return normalizeDomain(u.Hostname()), nil
}

func normalizeDomain(host string) string {
	host = strings.TrimSpace(strings.ToLower(host))
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	return strings.TrimPrefix(host, "www.")
}

func assertURLAllowed(canonical string, cfg WebCrawlConfig) error {
	if err := assertSafeFetchTarget(canonical); err != nil {
		return err
	}
	host, err := hostFromURL(canonical)
	if err != nil {
		return err
	}
	for _, allowed := range cfg.AllowedDomains {
		if domainMatches(host, allowed, cfg.FollowSubdomains) {
			return nil
		}
	}
	return fmt.Errorf("host %q not in allowed_domains", host)
}

func domainMatches(host, allowed string, followSubdomains bool) bool {
	host = normalizeDomain(host)
	allowed = normalizeDomain(allowed)
	if host == allowed {
		return true
	}
	if followSubdomains && strings.HasSuffix(host, "."+allowed) {
		return true
	}
	return false
}

// assertSafeFetchTarget blocks SSRF to private/link-local/metadata addresses.
func assertSafeFetchTarget(raw string) error {
	u, err := url.Parse(raw)
	if err != nil {
		return err
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("unsupported scheme %q", u.Scheme)
	}
	host := u.Hostname()
	if host == "" {
		return fmt.Errorf("missing host")
	}
	lower := strings.ToLower(host)
	if lower == "localhost" || strings.HasSuffix(lower, ".localhost") || lower == "0.0.0.0" {
		return fmt.Errorf("blocked host %q", host)
	}
	ips, err := net.LookupIP(host)
	if err != nil {
		return fmt.Errorf("DNS lookup failed: %w", err)
	}
	for _, ip := range ips {
		if isBlockedIP(ip) {
			return fmt.Errorf("blocked IP %s for host %q", ip.String(), host)
		}
	}
	return nil
}

func isBlockedIP(ip net.IP) bool {
	if ip == nil {
		return true
	}
	if ip.IsLoopback() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsPrivate() {
		return true
	}
	if ip4 := ip.To4(); ip4 != nil {
		// AWS/GCP metadata
		if ip4[0] == 169 && ip4[1] == 254 {
			return true
		}
	}
	return false
}

func SourceURIForWeb(canonicalURL string) string {
	return "web:" + canonicalURL
}

func webURLFromSourceURI(uri string) string {
	return strings.TrimPrefix(strings.TrimSpace(uri), "web:")
}

func fileNameFromWebURL(canonical string) string {
	u, err := url.Parse(canonical)
	if err != nil || u.Path == "" || u.Path == "/" {
		return "index.html"
	}
	base := u.Path
	if idx := strings.LastIndex(base, "/"); idx >= 0 {
		base = base[idx+1:]
	}
	if base == "" {
		return "index.html"
	}
	if !strings.Contains(base, ".") {
		return base + ".html"
	}
	return base
}

func resolveLink(baseURL, href string) (string, error) {
	href = strings.TrimSpace(href)
	if href == "" || strings.HasPrefix(href, "#") ||
		strings.HasPrefix(strings.ToLower(href), "mailto:") ||
		strings.HasPrefix(strings.ToLower(href), "javascript:") ||
		strings.HasPrefix(strings.ToLower(href), "tel:") {
		return "", fmt.Errorf("skip")
	}
	base, err := url.Parse(baseURL)
	if err != nil {
		return "", err
	}
	ref, err := url.Parse(href)
	if err != nil {
		return "", err
	}
	resolved := base.ResolveReference(ref)
	resolved.Fragment = ""
	if resolved.Scheme != "http" && resolved.Scheme != "https" {
		return "", fmt.Errorf("skip")
	}
	return CanonicalWebURL(resolved.String())
}
