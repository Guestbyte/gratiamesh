package knowledgesvc

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	defaultWebMaxDepth     = 2
	defaultWebMaxPages     = 500
	defaultWebRateLimitRPS = 1.0
	defaultWebUserAgent    = "GratiaMesh-Crawler/2.0 (+https://github.com/opensistemas/gratiamesh)"
	defaultWebMaxBodyBytes = 5 * 1024 * 1024
)

// WebCrawlConfig is stored in gratia.knowledge.web_inline_config.
type WebCrawlConfig struct {
	SeedURLs        []string `json:"seed_urls"`
	SitemapURL      string   `json:"sitemap_url,omitempty"`
	AllowedDomains  []string `json:"allowed_domains,omitempty"`
	MaxDepth        int      `json:"max_depth,omitempty"`
	MaxPages        int      `json:"max_pages,omitempty"`
	RespectRobots   *bool    `json:"respect_robots,omitempty"`
	IncludePatterns []string `json:"include_patterns,omitempty"`
	ExcludePatterns []string `json:"exclude_patterns,omitempty"`
	UserAgent       string   `json:"user_agent,omitempty"`
	RateLimitRPS    float64  `json:"rate_limit_rps,omitempty"`
	FollowSubdomains bool    `json:"follow_subdomains,omitempty"`
}

func ParseWebCrawlConfig(raw []byte) (WebCrawlConfig, error) {
	var cfg WebCrawlConfig
	if len(raw) == 0 {
		return cfg, fmt.Errorf("empty web crawl config")
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("invalid web crawl config: %w", err)
	}
	return NormalizeWebCrawlConfig(cfg)
}

func NormalizeWebCrawlConfig(cfg WebCrawlConfig) (WebCrawlConfig, error) {
	seeds := make([]string, 0, len(cfg.SeedURLs))
	for _, u := range cfg.SeedURLs {
		u = strings.TrimSpace(u)
		if u != "" {
			seeds = append(seeds, u)
		}
	}
	cfg.SeedURLs = seeds
	if len(cfg.SeedURLs) == 0 {
		return cfg, fmt.Errorf("at least one seed_url is required")
	}
	cfg.SitemapURL = strings.TrimSpace(cfg.SitemapURL)
	if cfg.MaxDepth <= 0 {
		cfg.MaxDepth = defaultWebMaxDepth
	}
	if cfg.MaxDepth > 10 {
		cfg.MaxDepth = 10
	}
	if cfg.MaxPages <= 0 {
		cfg.MaxPages = defaultWebMaxPages
	}
	if cfg.MaxPages > 10000 {
		cfg.MaxPages = 10000
	}
	if cfg.RateLimitRPS <= 0 {
		cfg.RateLimitRPS = defaultWebRateLimitRPS
	}
	if strings.TrimSpace(cfg.UserAgent) == "" {
		cfg.UserAgent = defaultWebUserAgent
	}
	domains := make([]string, 0, len(cfg.AllowedDomains))
	for _, d := range cfg.AllowedDomains {
		d = normalizeDomain(d)
		if d != "" {
			domains = append(domains, d)
		}
	}
	if len(domains) == 0 {
		for _, u := range cfg.SeedURLs {
			if d, err := hostFromURL(u); err == nil && d != "" {
				domains = append(domains, d)
			}
		}
	}
	seen := make(map[string]struct{})
	uniq := make([]string, 0, len(domains))
	for _, d := range domains {
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		uniq = append(uniq, d)
	}
	cfg.AllowedDomains = uniq
	if len(cfg.AllowedDomains) == 0 {
		return cfg, fmt.Errorf("could not derive allowed_domains from seed URLs")
	}
	for i, u := range cfg.SeedURLs {
		canonical, err := CanonicalWebURL(u)
		if err != nil {
			return cfg, fmt.Errorf("seed_urls[%d]: %w", i, err)
		}
		if err := assertURLAllowed(canonical, cfg); err != nil {
			return cfg, fmt.Errorf("seed_urls[%d]: %w", i, err)
		}
		cfg.SeedURLs[i] = canonical
	}
	if cfg.SitemapURL != "" {
		canonical, err := CanonicalWebURL(cfg.SitemapURL)
		if err != nil {
			return cfg, fmt.Errorf("sitemap_url: %w", err)
		}
		if err := assertURLAllowed(canonical, cfg); err != nil {
			return cfg, fmt.Errorf("sitemap_url: %w", err)
		}
		cfg.SitemapURL = canonical
	}
	return cfg, nil
}

func (c WebCrawlConfig) RespectRobotsEnabled() bool {
	if c.RespectRobots == nil {
		return true
	}
	return *c.RespectRobots
}

// ValidateWebCreateInput validates web collection create payload.
func ValidateWebCreateInput(inlineJSON []byte) ([]byte, error) {
	cfg, err := ParseWebCrawlConfig(inlineJSON)
	if err != nil {
		return nil, err
	}
	return json.Marshal(cfg)
}

// WebConfigFromKnowledge reads web_inline_config from a knowledge row.
func WebConfigFromKnowledge(raw []byte) (WebCrawlConfig, error) {
	return ParseWebCrawlConfig(raw)
}
