package oidc

import (
	"net/url"
	"strings"
)

const (
	loginV2  = "/v2/login"
	loginApp = "/app/login"
)

// SafeNext allowlists post-login paths under /v2 and /app.
func SafeNext(raw, fallback string) string {
	if fallback == "" {
		fallback = "/v2/"
	}
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return fallback
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fallback
	}
	if u.IsAbs() || u.Host != "" || u.Scheme != "" {
		return fallback
	}
	path := u.EscapedPath()
	if path == "" {
		path = u.Path
	}
	if strings.HasPrefix(path, "//") {
		return fallback
	}
	if !strings.HasPrefix(path, "/v2") && !strings.HasPrefix(path, "/app") {
		return fallback
	}
	out := path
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
