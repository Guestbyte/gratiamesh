package knowledgesvc

import (
	"context"
	"strings"
	"testing"

	"github.com/temoto/robotstxt"
)

func TestParseHTMLLinks_titleAndDedup(t *testing.T) {
	html := []byte(`<!doctype html><html><head><title> Demo Page </title></head>
<body>
<a href="/a">A</a>
<a href="/a">A dup</a>
<a href="https://example.com/b">B</a>
<a href="#frag">skip</a>
<a href="mailto:x@y.z">skip</a>
</body></html>`)
	title, links := parseHTMLLinks("https://example.com/base/", html)
	if title != "Demo Page" {
		t.Fatalf("title=%q", title)
	}
	if len(links) != 2 {
		t.Fatalf("links=%v want 2 unique", links)
	}
	joined := strings.Join(links, " ")
	if !strings.Contains(joined, "https://example.com/a") {
		t.Fatalf("missing /a in %v", links)
	}
	if !strings.Contains(joined, "https://example.com/b") {
		t.Fatalf("missing /b in %v", links)
	}
}

func TestPathAllowed_includeExclude(t *testing.T) {
	cfg := WebCrawlConfig{
		IncludePatterns: []string{`^/docs/`},
		ExcludePatterns: []string{`/draft`},
	}
	cases := []struct {
		url  string
		want bool
	}{
		{"https://example.com/docs/a", true},
		{"https://example.com/docs/draft/x", false},
		{"https://example.com/blog/a", false},
	}
	for _, tc := range cases {
		if got := pathAllowed(tc.url, cfg); got != tc.want {
			t.Fatalf("pathAllowed(%s)=%v want %v", tc.url, got, tc.want)
		}
	}
}

func TestMatchPattern_regexAndLiteral(t *testing.T) {
	if !matchPattern(`^/api/`, "/api/v1", "https://x/api/v1") {
		t.Fatal("regex should match path")
	}
	if matchPattern(`^/api/`, "/blog", "https://x/blog") {
		t.Fatal("regex should not match")
	}
	if !matchPattern("literal-bit", "/foo/literal-bit/bar", "https://x") {
		t.Fatal("invalid regex should fall back to contains")
	}
}

func TestParseSitemap_urlset(t *testing.T) {
	cfg := WebCrawlConfig{
		AllowedDomains: []string{"example.com"},
	}
	body := []byte(`<?xml version="1.0" encoding="UTF-8"?>
<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">
  <url><loc>https://example.com/a</loc></url>
  <url><loc>https://example.com/b</loc></url>
  <url><loc>https://evil.example.net/x</loc></url>
</urlset>`)
	urls, err := parseSitemap(context.Background(), body, cfg, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(urls) != 2 {
		t.Fatalf("urls=%v want 2 in allowed domain", urls)
	}
}

func TestParseSitemap_depthCap(t *testing.T) {
	urls, err := parseSitemap(context.Background(), []byte(`<urlset></urlset>`), WebCrawlConfig{}, 4)
	if err != nil {
		t.Fatal(err)
	}
	if len(urls) != 0 {
		t.Fatalf("depth>3 should return empty, got %v", urls)
	}
}

func TestRobotsCache_allowedFromSeededCache(t *testing.T) {
	// temoto/robotstxt treats bare prefixes oddly for some UAs; Disallow:/ is reliable.
	data, err := robotstxt.FromString("User-agent: *\nDisallow: /\nAllow: /public\n")
	if err != nil {
		t.Fatal(err)
	}
	c := newRobotsCache()
	c.items["https://example.com"] = data

	ua := defaultWebUserAgent
	cfg := WebCrawlConfig{UserAgent: ua}
	ok, err := c.allowed(context.Background(), cfg, "https://example.com/public/doc")
	if err != nil || !ok {
		t.Fatalf("allowlisted path: ok=%v err=%v", ok, err)
	}
	ok, err = c.allowed(context.Background(), cfg, "https://example.com/secret")
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("expected non-allowlisted path blocked by Disallow:/")
	}
}

func TestRobotsCache_respectDisabled(t *testing.T) {
	off := false
	cfg := WebCrawlConfig{RespectRobots: &off, UserAgent: defaultWebUserAgent}
	c := newRobotsCache()
	ok, err := c.allowed(context.Background(), cfg, "https://example.com/anything")
	if err != nil || !ok {
		t.Fatalf("respect_robots=false should allow: ok=%v err=%v", ok, err)
	}
}

func TestBuildInitialFrontier_seedsAndSitemap(t *testing.T) {
	cfg := WebCrawlConfig{SeedURLs: []string{"https://example.com/", "https://example.com/"}}
	out := buildInitialFrontier(cfg, []string{"https://example.com/from-sm", "https://example.com/"})
	if len(out) != 2 {
		t.Fatalf("frontier=%+v want 2 unique", out)
	}
}
