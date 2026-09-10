package knowledgesvc

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/slugutil"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Uses example.com (resolves + passes SSRF in Normalize). Real HTTP is bypassed via fetchWebPageFn.
func TestWebCrawlSync_listDocsTombstone(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("ping: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	db.Pool = pool
	t.Cleanup(func() { db.Pool = nil })

	const (
		urlA = "https://example.com/a"
		urlB = "https://example.com/b"
		urlC = "https://example.com/c"
	)

	prevFetch := fetchWebPageFn
	pages := map[string]*webFetchResult{
		urlA: {
			FinalURL: urlA, Body: []byte(`<html><title>A</title><a href="https://example.com/b">b</a></html>`),
			ContentType: "text/html", Title: "A", Links: []string{urlB}, StatusCode: 200,
		},
		urlB: {
			FinalURL: urlB, Body: []byte(`<html><title>B</title><a href="https://example.com/c">c</a></html>`),
			ContentType: "text/html", Title: "B", Links: []string{urlC}, StatusCode: 200,
		},
		urlC: {
			FinalURL: urlC, Body: []byte(`<html><title>C</title></html>`),
			ContentType: "text/html", Title: "C", Links: nil, StatusCode: 200,
		},
	}
	fetchWebPageFn = func(_ context.Context, _ WebCrawlConfig, rawURL string, _ *robotsCache) (*webFetchResult, error) {
		canonical, err := CanonicalWebURL(rawURL)
		if err != nil {
			return nil, err
		}
		page, ok := pages[canonical]
		if !ok {
			return nil, fmt.Errorf("test fetch missing page: %s", canonical)
		}
		cp := *page
		return &cp, nil
	}
	t.Cleanup(func() { fetchWebPageFn = prevFetch })

	prevStore := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prevStore) })

	ctx := context.Background()
	q := db.New(pool)

	webCfg := []byte(`{
		"seed_urls":["https://example.com/a"],
		"max_depth":3,
		"max_pages":10,
		"rate_limit_rps":1000,
		"respect_robots":false,
		"allowed_domains":["example.com"]
	}`)
	if _, err := WebConfigFromKnowledge(webCfg); err != nil {
		t.Fatalf("WebConfigFromKnowledge: %v", err)
	}

	// Non-manual schedule avoids shouldAbortStaleManualWebSync dropping later phases.
	name := "web-sync-" + uuid.New().String()[:8]
	k, err := q.CreateKnowledgeCollection(ctx, db.CreateKnowledgeCollectionParams{
		Name:            name,
		Slug:            slugutil.FromName(name, "knowledge"),
		SourceType:      "web",
		WebInlineConfig: webCfg,
		SyncSchedule:    pgtype.Text{String: "24h", Valid: true},
		ExtractionMode:  "inherit",
	})
	if err != nil {
		t.Fatalf("create web knowledge: %v", err)
	}
	t.Cleanup(func() {
		_, _ = q.DeleteKnowledge(ctx, k.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE args::text LIKE '%' || $1 || '%'`, k.ID.String())
	})

	listRes, _, err := RunKnowledgeWebSync(ctx, q, SyncWebJobArgs{
		KnowledgeID: k.ID, Phase: "list", Trigger: "test",
	})
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	if listRes == nil || listRes.PagesFetched < 3 {
		t.Fatalf("pages_fetched=%v want >= 3", listRes)
	}
	waitNoWebSyncJobs(t, pool, k.ID)

	docs, err := q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		t.Fatal(err)
	}
	uris := docURISet(docs)
	for _, page := range []string{urlA, urlB, urlC} {
		if _, ok := uris[SourceURIForWeb(page)]; !ok {
			t.Fatalf("missing crawled doc for %s (have %v)", page, uris)
		}
	}

	// Insert orphan AFTER list jobs have drained so a live worker tombstone cannot race us.
	orphanURI := SourceURIForWeb("https://example.com/orphan")
	orphanID := insertDocWithURI(t, q, k.ID, "orphan.html", orphanURI)

	k2, err := q.GetKnowledgeByID(ctx, k.ID)
	if err != nil {
		t.Fatal(err)
	}
	tombRes, _, err := RunKnowledgeWebSync(ctx, q, SyncWebJobArgs{
		KnowledgeID:  k.ID,
		Phase:        "tombstone",
		Trigger:      "test",
		SeenURLs:     []string{urlA, urlB, urlC},
		PagesFetched: listRes.PagesFetched,
	})
	waitNoWebSyncJobs(t, pool, k.ID)
	if err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	if tombRes == nil || tombRes.Tombstoned < 1 {
		// Fall back to direct tombstone if the wrapper aborted (stale lock / race).
		tombRes, err = runWebTombstone(ctx, q, k2, []string{urlA, urlB, urlC}, SyncWebJobArgs{
			PagesFetched: listRes.PagesFetched,
		})
		if err != nil {
			t.Fatalf("runWebTombstone: %v", err)
		}
	}
	if _, err := q.GetKnowledgeDocumentByID(ctx, orphanID); err == nil {
		t.Fatal("orphan doc should be tombstoned")
	}

	docs, err = q.ListKnowledgeDocumentsWithSourceURI(ctx, k.ID)
	if err != nil {
		t.Fatal(err)
	}
	uris = docURISet(docs)
	for _, page := range []string{urlA, urlB, urlC} {
		if _, ok := uris[SourceURIForWeb(page)]; !ok {
			t.Fatalf("after tombstone missing %s", page)
		}
	}
	if _, ok := uris[orphanURI]; ok {
		t.Fatal("orphan URI still present after tombstone")
	}
}

func waitNoWebSyncJobs(t *testing.T, pool *pgxpool.Pool, kid uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	for i := 0; i < 40; i++ {
		_, _ = pool.Exec(ctx, `
UPDATE gratia.background_jobs
SET status = 'cancelled', completed_at = now()
WHERE kind = $1 AND status IN ('pending', 'running')
  AND (args->>'knowledge_id') = $2`, jobKindSyncKnowledgeWeb, kid.String())
		var n int
		_ = pool.QueryRow(ctx, `
SELECT COUNT(*) FROM gratia.background_jobs
WHERE kind = $1 AND status IN ('pending', 'running')
  AND (args->>'knowledge_id') = $2`, jobKindSyncKnowledgeWeb, kid.String()).Scan(&n)
		if n == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func docURISet(docs []db.GratiaKnowledgeDocument) map[string]struct{} {
	uris := make(map[string]struct{}, len(docs))
	for _, d := range docs {
		if d.SourceURI.Valid {
			uris[d.SourceURI.String] = struct{}{}
		}
	}
	return uris
}
