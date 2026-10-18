package knowledgesvc

import (
	"context"
	"encoding/xml"
	"fmt"
	"strings"
)

// ensureAllowedHost adds host to cfg.AllowedDomains when missing (e.g. feed on cdn host, articles on www).
func (cfg *WebCrawlConfig) ensureAllowedHost(host string) {
	host = normalizeDomain(host)
	if host == "" {
		return
	}
	for _, d := range cfg.AllowedDomains {
		if domainMatches(host, d, cfg.FollowSubdomains) {
			return
		}
	}
	cfg.AllowedDomains = append(cfg.AllowedDomains, host)
}

// discoverFeedEntryURLs fetches an RSS/Atom feed and returns article links to crawl.
func discoverFeedEntryURLs(ctx context.Context, cfg *WebCrawlConfig, feedURL string, robots *robotsCache) ([]string, error) {
	canonical, err := CanonicalWebURL(feedURL)
	if err != nil {
		return nil, err
	}
	if err := assertURLAllowed(canonical, *cfg); err != nil {
		return nil, err
	}
	ok, err := robots.allowed(ctx, *cfg, canonical)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("blocked by robots.txt")
	}
	body, ct, err := fetchRaw(ctx, *cfg, canonical)
	if err != nil {
		return nil, err
	}
	if !isFeedContent(canonical, ct, body) {
		return nil, fmt.Errorf("not a syndication feed")
	}
	links, err := parseFeedLinks(body, canonical)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(links))
	seen := make(map[string]struct{})
	for _, raw := range links {
		resolved, err := resolveLink(canonical, raw)
		if err != nil {
			continue
		}
		if host, err := hostFromURL(resolved); err == nil {
			cfg.ensureAllowedHost(host)
		}
		if err := assertURLAllowed(resolved, *cfg); err != nil {
			continue
		}
		if _, dup := seen[resolved]; dup {
			continue
		}
		seen[resolved] = struct{}{}
		out = append(out, resolved)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("feed contains no crawlable article links")
	}
	return out, nil
}

// expandWebFrontierFeeds replaces feed seed URLs with their article links in the crawl frontier.
func expandWebFrontierFeeds(ctx context.Context, cfg *WebCrawlConfig, frontier []webFrontierItem, robots *robotsCache) []webFrontierItem {
	if len(frontier) == 0 {
		return frontier
	}
	// When max_depth is 0, treat seed URLs as documents to index directly.
	// Do not expand feeds or follow any links.
	if cfg.MaxDepth == 0 {
		return frontier
	}
	out := make([]webFrontierItem, 0, len(frontier))
	for _, item := range frontier {
		links, err := discoverFeedEntryURLs(ctx, cfg, item.URL, robots)
		if err != nil || len(links) == 0 {
			out = append(out, item)
			continue
		}
		for _, link := range links {
			out = append(out, webFrontierItem{URL: link, Depth: item.Depth})
		}
	}
	return out
}

func isFeedContent(url, contentType string, body []byte) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "rss") || strings.Contains(ct, "atom") ||
		strings.Contains(ct, "xml") {
		return true
	}
	lower := strings.ToLower(url)
	if strings.HasSuffix(lower, ".xml") || strings.HasSuffix(lower, ".rss") ||
		strings.Contains(lower, "/rss") || strings.Contains(lower, "/feed") {
		return true
	}
	snippet := strings.ToLower(string(body))
	if len(snippet) > 4096 {
		snippet = snippet[:4096]
	}
	return strings.Contains(snippet, "<rss") || strings.Contains(snippet, "<feed") ||
		strings.Contains(snippet, "<channel")
}

func parseFeedLinks(body []byte, baseURL string) ([]string, error) {
	if links := parseRSS2Links(body); len(links) > 0 {
		return links, nil
	}
	if links := parseAtomLinks(body); len(links) > 0 {
		return links, nil
	}
	return nil, fmt.Errorf("unrecognized feed format")
}

func parseRSS2Links(body []byte) []string {
	var doc struct {
		Channel struct {
			Items []struct {
				Link string `xml:"link"`
				GUID string `xml:"guid"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil
	}
	var out []string
	for _, it := range doc.Channel.Items {
		if u := strings.TrimSpace(it.Link); u != "" {
			out = append(out, u)
			continue
		}
		if u := strings.TrimSpace(it.GUID); strings.HasPrefix(u, "http") {
			out = append(out, u)
		}
	}
	return out
}

func parseAtomLinks(body []byte) []string {
	var doc struct {
		Entries []struct {
			Links []struct {
				Href string `xml:"href,attr"`
				Rel  string `xml:"rel,attr"`
			} `xml:"link"`
		} `xml:"entry"`
	}
	if err := xml.Unmarshal(body, &doc); err != nil {
		return nil
	}
	var out []string
	for _, entry := range doc.Entries {
		var alternate string
		for _, l := range entry.Links {
			href := strings.TrimSpace(l.Href)
			if href == "" || !strings.HasPrefix(href, "http") {
				continue
			}
			rel := strings.TrimSpace(strings.ToLower(l.Rel))
			if rel == "" || rel == "alternate" {
				alternate = href
				break
			}
		}
		if alternate != "" {
			out = append(out, alternate)
		}
	}
	return out
}
