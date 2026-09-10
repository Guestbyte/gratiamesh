package knowledgesvc

import "testing"

func TestAppendWebFrontierLinks_unchangedPageStillExpands(t *testing.T) {
	args := SyncWebJobArgs{PagesFetched: 1}
	cfg := WebCrawlConfig{MaxDepth: 3, MaxPages: 50}
	visited := map[string]struct{}{"https://opensistemas.com/": {}}
	page := &webFetchResult{
		FinalURL: "https://opensistemas.com/",
		Links: []string{
			"https://opensistemas.com/contacto/",
			"https://opensistemas.com/proyectos-de-datos-para-empresas/",
		},
	}
	appendWebFrontierLinks(&args, cfg, webFrontierItem{URL: "https://opensistemas.com/", Depth: 0}, page, visited)
	if len(args.Frontier) != 2 {
		t.Fatalf("frontier len = %d, want 2", len(args.Frontier))
	}
}
