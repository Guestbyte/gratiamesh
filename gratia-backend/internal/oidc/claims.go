package oidc

import "strings"

// EmailDomainAllowed reports whether email's domain is on the provider allowlist.
func EmailDomainAllowed(email string, domains []string) bool {
	email = strings.TrimSpace(strings.ToLower(email))
	at := strings.LastIndex(email, "@")
	if at < 1 || at == len(email)-1 {
		return false
	}
	domain := email[at+1:]
	for _, allowed := range domains {
		if strings.EqualFold(strings.TrimSpace(allowed), domain) && domain != "" {
			return true
		}
	}
	return false
}

// StringClaim reads a string claim. Missing or non-string values are empty.
func StringClaim(claims map[string]any, name string) string {
	if name == "" || claims == nil {
		return ""
	}
	raw, ok := claims[name]
	if !ok || raw == nil {
		return ""
	}
	s, ok := raw.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

// BoolClaim accepts JSON booleans and the strings "true" / "false".
func BoolClaim(claims map[string]any, name string) bool {
	if claims == nil {
		return false
	}
	raw, ok := claims[name]
	if !ok {
		return false
	}
	switch v := raw.(type) {
	case bool:
		return v
	case string:
		return strings.EqualFold(strings.TrimSpace(v), "true")
	default:
		return false
	}
}

// StringListClaim reads a string, a comma-separated string, or an array of strings.
func StringListClaim(claims map[string]any, name string) []string {
	if claims == nil || name == "" {
		return nil
	}
	raw, ok := claims[name]
	if !ok || raw == nil {
		return nil
	}
	switch v := raw.(type) {
	case string:
		return splitList(v)
	case []any:
		out := make([]string, 0, len(v))
		for _, item := range v {
			s, ok := item.(string)
			if !ok {
				continue
			}
			s = strings.TrimSpace(s)
			if s != "" {
				out = append(out, s)
			}
		}
		return out
	default:
		return nil
	}
}

func splitList(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// SafeNextPath keeps redirects inside the console or the end-user app.
func SafeNextPath(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" || strings.Contains(raw, "://") || strings.HasPrefix(raw, "//") || strings.Contains(raw, "\\") {
		return "/v2/"
	}
	if !strings.HasPrefix(raw, "/") {
		return "/v2/"
	}
	path := raw
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if path == "/v2" || path == "/app" || strings.HasPrefix(path, "/v2/") || strings.HasPrefix(path, "/app/") {
		return raw
	}
	return "/v2/"
}
