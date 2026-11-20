package websearch

import (
	"net/url"
	"strings"
	"unicode/utf8"
)

func filterResults(cfg Config, results []Result) []Result {
	if len(results) == 0 {
		return results
	}
	out := make([]Result, 0, len(results))
	for _, r := range results {
		host := hostOf(r.URL)
		if host == "" {
			continue
		}
		if len(cfg.DenyDomains) > 0 && domainMatch(host, cfg.DenyDomains) {
			continue
		}
		if len(cfg.AllowDomains) > 0 && !domainMatch(host, cfg.AllowDomains) {
			continue
		}
		r.Snippet = truncateRunes(r.Snippet, MaxSnippetRunes)
		out = append(out, r)
	}
	return out
}

func hostOf(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return ""
	}
	h := strings.ToLower(u.Hostname())
	return strings.TrimPrefix(h, "www.")
}

func domainMatch(host string, domains []string) bool {
	for _, d := range domains {
		if host == d || strings.HasSuffix(host, "."+d) {
			return true
		}
	}
	return false
}

func truncateRunes(s string, max int) string {
	if max <= 0 || utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "…"
}
