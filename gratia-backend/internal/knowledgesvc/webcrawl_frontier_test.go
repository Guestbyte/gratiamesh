package knowledgesvc

import "testing"

func TestAppendWebFrontierLinks_unchangedPageStillExpands(t *testing.T) {
	args := SyncWebJobArgs{PagesFetched: 1}
	cfg := WebCrawlConfig{MaxDepth: 3, MaxPages: 50}
	visited := map[string]struct{}{"https://example.com/": {}}
	page := &webFetchResult{
		FinalURL: "https://example.com/",
		Links: []string{
			"https://example.com/contacto/",
			"https://example.com/proyectos-de-datos-para-empresas/",
		},
	}
	appendWebFrontierLinks(&args, cfg, webFrontierItem{URL: "https://example.com/", Depth: 0}, page, visited)
	if len(args.Frontier) != 2 {
		t.Fatalf("frontier len = %d, want 2", len(args.Frontier))
	}
}
