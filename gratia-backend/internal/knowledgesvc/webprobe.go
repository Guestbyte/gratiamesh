package knowledgesvc

import (
	"context"
	"fmt"
	"strings"

	"gratia/internal/db"
)

// WebProbeResult is returned by web-probe API.
type WebProbeResult struct {
	OK      bool            `json:"ok"`
	Message string          `json:"message,omitempty"`
	Sample  *WebProbeSample `json:"sample,omitempty"`
}

type WebProbeSample struct {
	SeedURL    string   `json:"seed_url,omitempty"`
	Title      string   `json:"title,omitempty"`
	LinkCount  int      `json:"link_count,omitempty"`
	SampleURLs []string `json:"sample_urls,omitempty"`
}

// ProbeWebConfig fetches the first seed URL and returns a connectivity sample.
func ProbeWebConfig(ctx context.Context, inlineJSON []byte) (*WebProbeResult, error) {
	cfg, err := ParseWebCrawlConfig(inlineJSON)
	if err != nil {
		return &WebProbeResult{OK: false, Message: err.Error()}, nil
	}
	if len(cfg.SeedURLs) == 0 {
		return &WebProbeResult{OK: false, Message: "at least one seed_url is required"}, nil
	}
	seed := cfg.SeedURLs[0]
	robots := newRobotsCache()
	page, err := fetchWebPageFn(ctx, cfg, seed, robots)
	if err != nil {
		links, feedErr := discoverFeedEntryURLs(ctx, &cfg, seed, robots)
		if feedErr != nil {
			return &WebProbeResult{OK: false, Message: err.Error()}, nil
		}
		sample := &WebProbeSample{SeedURL: seed, Title: "RSS/Atom feed", LinkCount: len(links)}
		const maxLinks = 8
		for i, link := range links {
			if i >= maxLinks {
				break
			}
			sample.SampleURLs = append(sample.SampleURLs, link)
		}
		msg := fmt.Sprintf("connected — syndication feed with %d article link(s)", len(links))
		return &WebProbeResult{OK: true, Message: msg, Sample: sample}, nil
	}
	sample := &WebProbeSample{
		SeedURL:   seed,
		Title:     page.Title,
		LinkCount: len(page.Links),
	}
	const maxLinks = 8
	for i, link := range page.Links {
		if i >= maxLinks {
			break
		}
		sample.SampleURLs = append(sample.SampleURLs, link)
	}
	msg := fmt.Sprintf("connected — fetched %q (%d link(s) on page)", strings.TrimSpace(page.Title), len(page.Links))
	if strings.TrimSpace(page.Title) == "" {
		msg = fmt.Sprintf("connected — fetched %s (%d link(s) on page)", seed, len(page.Links))
	}
	return &WebProbeResult{OK: true, Message: msg, Sample: sample}, nil
}

// WebDisplayLocation summarizes web source for UI.
type WebDisplayLocation struct {
	SeedURLs       []string
	SitemapURL     string
	AllowedDomains []string
	MaxDepth       int
	MaxPages       int
}

func WebDisplayLocationFor(k db.GratiaKnowledge) WebDisplayLocation {
	loc := WebDisplayLocation{}
	if cfg, err := ParseWebCrawlConfig(k.WebInlineConfig); err == nil {
		loc.SeedURLs = cfg.SeedURLs
		loc.SitemapURL = cfg.SitemapURL
		loc.AllowedDomains = cfg.AllowedDomains
		loc.MaxDepth = cfg.MaxDepth
		loc.MaxPages = cfg.MaxPages
	}
	return loc
}
