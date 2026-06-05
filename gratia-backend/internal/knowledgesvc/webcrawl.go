package knowledgesvc

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/PuerkitoBio/goquery"
	"github.com/temoto/robotstxt"
)

type webFrontierItem struct {
	URL   string `json:"url"`
	Depth int    `json:"depth"`
}

type webFetchResult struct {
	FinalURL    string
	Body        []byte
	ContentType string
	Title       string
	Links       []string
	StatusCode  int
}

type robotsCache struct {
	mu    sync.Mutex
	items map[string]*robotstxt.RobotsData
}

func newRobotsCache() *robotsCache {
	return &robotsCache{items: make(map[string]*robotstxt.RobotsData)}
}

func (c *robotsCache) allowed(ctx context.Context, cfg WebCrawlConfig, pageURL string) (bool, error) {
	if !cfg.RespectRobotsEnabled() {
		return true, nil
	}
	u, err := url.Parse(pageURL)
	if err != nil {
		return false, err
	}
	host := u.Scheme + "://" + u.Host
	c.mu.Lock()
	data, ok := c.items[host]
	c.mu.Unlock()
	if !ok {
		robotsURL := host + "/robots.txt"
		if err := assertSafeFetchTarget(robotsURL); err != nil {
			return false, err
		}
		body, _, err := fetchRaw(ctx, cfg, robotsURL)
		if err != nil {
			data, _ = robotstxt.FromString("")
		} else {
			data, err = robotstxt.FromBytes(body)
			if err != nil {
				data, _ = robotstxt.FromString("")
			}
		}
		c.mu.Lock()
		c.items[host] = data
		c.mu.Unlock()
	}
	path := u.Path
	if path == "" {
		path = "/"
	}
	return data.TestAgent(cfg.UserAgent, path), nil
}

func fetchRaw(ctx context.Context, cfg WebCrawlConfig, rawURL string) ([]byte, string, error) {
	if err := assertSafeFetchTarget(rawURL); err != nil {
		return nil, "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, "", err
	}
	req.Header.Set("User-Agent", cfg.UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,text/plain;q=0.9,*/*;q=0.8")
	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return fmt.Errorf("too many redirects")
			}
			if err := assertSafeFetchTarget(req.URL.String()); err != nil {
				return err
			}
			return nil
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, "", fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, defaultWebMaxBodyBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(body) > defaultWebMaxBodyBytes {
		return nil, "", fmt.Errorf("response too large")
	}
	ct := resp.Header.Get("Content-Type")
	return body, ct, nil
}

func fetchWebPage(ctx context.Context, cfg WebCrawlConfig, rawURL string, robots *robotsCache) (*webFetchResult, error) {
	canonical, err := CanonicalWebURL(rawURL)
	if err != nil {
		return nil, err
	}
	if err := assertURLAllowed(canonical, cfg); err != nil {
		return nil, err
	}
	ok, err := robots.allowed(ctx, cfg, canonical)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, fmt.Errorf("blocked by robots.txt")
	}
	if !pathAllowed(canonical, cfg) {
		return nil, fmt.Errorf("blocked by include/exclude patterns")
	}

	body, ct, err := fetchRaw(ctx, cfg, canonical)
	if err != nil {
		return nil, err
	}
	ctLower := strings.ToLower(ct)
	isHTML := strings.Contains(ctLower, "text/html") || strings.Contains(ctLower, "application/xhtml")
	isFeed := strings.Contains(ctLower, "rss") || strings.Contains(ctLower, "atom") || strings.Contains(ctLower, "xml")
	if !isHTML && !isFeed {
		return nil, fmt.Errorf("not HTML or feed content")
	}

	title, links := "", []string(nil)
	if isHTML {
		title, links = parseHTMLLinks(canonical, body)
	}
	return &webFetchResult{
		FinalURL:    canonical,
		Body:        body,
		ContentType: ct,
		Title:       title,
		Links:       links,
		StatusCode:  200,
	}, nil
}

func parseHTMLLinks(baseURL string, body []byte) (title string, links []string) {
	doc, err := goquery.NewDocumentFromReader(strings.NewReader(string(body)))
	if err != nil {
		return "", nil
	}
	title = strings.TrimSpace(doc.Find("title").First().Text())
	seen := make(map[string]struct{})
	doc.Find("a[href]").Each(func(_ int, s *goquery.Selection) {
		href, ok := s.Attr("href")
		if !ok {
			return
		}
		resolved, err := resolveLink(baseURL, href)
		if err != nil {
			return
		}
		if _, dup := seen[resolved]; dup {
			return
		}
		seen[resolved] = struct{}{}
		links = append(links, resolved)
	})
	return title, links
}

func pathAllowed(canonical string, cfg WebCrawlConfig) bool {
	u, err := url.Parse(canonical)
	if err != nil {
		return false
	}
	path := u.Path
	if len(cfg.ExcludePatterns) > 0 {
		for _, p := range cfg.ExcludePatterns {
			if matchPattern(p, path, canonical) {
				return false
			}
		}
	}
	if len(cfg.IncludePatterns) == 0 {
		return true
	}
	for _, p := range cfg.IncludePatterns {
		if matchPattern(p, path, canonical) {
			return true
		}
	}
	return false
}

func matchPattern(pattern, path, full string) bool {
	pattern = strings.TrimSpace(pattern)
	if pattern == "" {
		return false
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return strings.Contains(path, pattern) || strings.Contains(full, pattern)
	}
	return re.MatchString(path) || re.MatchString(full)
}

func hashWebBody(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha256:" + hex.EncodeToString(sum[:])
}

func discoverSitemapURLs(ctx context.Context, cfg WebCrawlConfig) ([]string, error) {
	if strings.TrimSpace(cfg.SitemapURL) == "" {
		return nil, nil
	}
	body, _, err := fetchRaw(ctx, cfg, cfg.SitemapURL)
	if err != nil {
		return nil, err
	}
	return parseSitemap(ctx, body, cfg, 0)
}

func parseSitemap(ctx context.Context, body []byte, cfg WebCrawlConfig, depth int) ([]string, error) {
	if depth > 3 {
		return nil, nil
	}
	var urlset struct {
		URLs []struct {
			Loc string `xml:"loc"`
		} `xml:"url"`
	}
	var index struct {
		Sitemaps []struct {
			Loc string `xml:"loc"`
		} `xml:"sitemap"`
	}
	out := make([]string, 0)
	if err := xml.Unmarshal(body, &urlset); err == nil && len(urlset.URLs) > 0 {
		for _, u := range urlset.URLs {
			if canonical, err := CanonicalWebURL(u.Loc); err == nil {
				if assertURLAllowed(canonical, cfg) == nil && pathAllowed(canonical, cfg) {
					out = append(out, canonical)
				}
			}
		}
		return out, nil
	}
	if err := xml.Unmarshal(body, &index); err == nil {
		for _, sm := range index.Sitemaps {
			subBody, _, err := fetchRaw(ctx, cfg, sm.Loc)
			if err != nil {
				continue
			}
			sub, err := parseSitemap(ctx, subBody, cfg, depth+1)
			if err == nil {
				out = append(out, sub...)
			}
		}
	}
	return out, nil
}

func buildInitialFrontier(cfg WebCrawlConfig, sitemapURLs []string) []webFrontierItem {
	seen := make(map[string]struct{})
	out := make([]webFrontierItem, 0)
	add := func(u string, depth int) {
		if _, ok := seen[u]; ok {
			return
		}
		seen[u] = struct{}{}
		out = append(out, webFrontierItem{URL: u, Depth: depth})
	}
	for _, u := range cfg.SeedURLs {
		add(u, 0)
	}
	for _, u := range sitemapURLs {
		add(u, 0)
	}
	return out
}
