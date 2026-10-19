package oidc

import (
	"net/url"
	"path"
	"strings"
)

const (
	loginV2  = "/v2/login"
	loginApp = "/app/login"
)

// SafeNext allowlists post-login paths under /v2/ and /app/.
// Prefix checks alone accept /v2evil and /apple; path.Clean plus a boundary stops that
// and browser-normalised open redirects such as /v2/..//evil.example.
func SafeNext(raw, fallback string) string {
	if fallback == "" {
		fallback = "/v2/"
	}
	raw = strings.TrimSpace(raw)
	if raw == "" || len(raw) > 512 || strings.Contains(raw, `\`) || strings.Contains(raw, "..") {
		return fallback
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return fallback
		}
	}
	u, err := url.Parse(raw)
	if err != nil || u.IsAbs() || u.Host != "" || u.Scheme != "" || u.User != nil {
		return fallback
	}
	if strings.HasPrefix(u.Path, "//") || strings.HasPrefix(u.EscapedPath(), "//") {
		return fallback
	}
	cleaned := path.Clean(u.Path)
	if cleaned == "/v2" || cleaned == "/app" {
		cleaned += "/"
	}
	if cleaned != "/v2/" && cleaned != "/app/" && !strings.HasPrefix(cleaned, "/v2/") && !strings.HasPrefix(cleaned, "/app/") {
		return fallback
	}
	out := cleaned
	if u.RawQuery != "" {
		out += "?" + u.RawQuery
	}
	if u.Fragment != "" {
		out += "#" + u.Fragment
	}
	return out
}

// DefaultNext chooses Console vs end-user chat from ui.admin_access.
func DefaultNext(hasAdmin bool) string {
	if hasAdmin {
		return "/v2/"
	}
	return "/app/"
}

// LoginErrorURL builds /v2/login?oidc_error= or /app/login depending on next.
func LoginErrorURL(next, code string) string {
	page := loginV2
	if strings.HasPrefix(SafeNext(next, "/v2/"), "/app") {
		page = loginApp
	}
	q := url.Values{}
	if code != "" {
		q.Set("oidc_error", code)
	}
	if next != "" {
		q.Set("next", SafeNext(next, ""))
		if q.Get("next") == "/v2/" || q.Get("next") == "" {
			q.Del("next")
		}
	}
	enc := q.Encode()
	if enc == "" {
		return page
	}
	return page + "?" + enc
}
