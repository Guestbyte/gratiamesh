package knowledgesvc

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func tombstoneTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("postgres ping failed: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

func insertFilesKnowledge(t *testing.T, pool *pgxpool.Pool, sourceType string) (uuid.UUID, db.GratiaKnowledge) {
	t.Helper()
	ctx := context.Background()
	var kid uuid.UUID
	name := "tombstone-" + uuid.New().String()[:8]
	err := pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge (name, slug, source_type, status)
VALUES ($1, $1, $2, 'ready')
RETURNING id`, name, sourceType).Scan(&kid)
	if err != nil {
		t.Fatalf("insert knowledge: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, kid)
	})
	k, err := db.New(pool).GetKnowledgeByID(ctx, kid)
	if err != nil {
		t.Fatalf("get knowledge: %v", err)
	}
	return kid, k
}

func insertDocWithURI(t *testing.T, q *db.Queries, kid uuid.UUID, name, uri string) uuid.UUID {
	t.Helper()
	doc, err := q.CreateKnowledgeDocument(context.Background(), db.CreateKnowledgeDocumentParams{
		KnowledgeID:   kid,
		FileName:      name,
		ContentType:   pgtype.Text{String: "text/plain", Valid: true},
		FileSize:      pgtype.Int8{Int64: 1, Valid: true},
		StorageKey:    pgtype.Text{},
		ExtractedText: pgtype.Text{},
		Status:        "ready",
		SourceURI:     pgtype.Text{String: uri, Valid: true},
	})
	if err != nil {
		t.Fatalf("create doc %s: %v", name, err)
	}
	return doc.ID
}

func TestRunGitTombstone_removesMissingPaths(t *testing.T) {
	prev := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prev) })

	pool := tombstoneTestPool(t)
	q := db.New(pool)
	kid, k := insertFilesKnowledge(t, pool, "git")
	scope := uuid.New().String()
	keepURI := "git-inline:" + scope + ":docs/keep.md"
	dropURI := "git-inline:" + scope + ":docs/drop.md"
	keepID := insertDocWithURI(t, q, kid, "keep.md", keepURI)
	dropID := insertDocWithURI(t, q, kid, "drop.md", dropURI)

	res, err := runGitTombstone(context.Background(), q, k, []string{"docs/keep.md"})
	if err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	if res.Tombstoned != 1 {
		t.Fatalf("tombstoned=%d want 1", res.Tombstoned)
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), keepID); err != nil {
		t.Fatalf("keep doc should remain: %v", err)
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), dropID); err == nil {
		t.Fatal("drop doc should be deleted")
	}
}

func TestRunWebTombstone_removesMissingURLs(t *testing.T) {
	prev := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prev) })

	pool := tombstoneTestPool(t)
	q := db.New(pool)
	kid, k := insertFilesKnowledge(t, pool, "web")
	keepURL := "https://example.com/a"
	dropURL := "https://example.com/b"
	keepID := insertDocWithURI(t, q, kid, "a.html", SourceURIForWeb(keepURL))
	dropID := insertDocWithURI(t, q, kid, "b.html", SourceURIForWeb(dropURL))

	res, err := runWebTombstone(context.Background(), q, k, []string{keepURL}, SyncWebJobArgs{
		PagesFetched: 2,
	})
	if err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	if res.Tombstoned != 1 {
		t.Fatalf("tombstoned=%d want 1", res.Tombstoned)
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), keepID); err != nil {
		t.Fatalf("keep doc should remain: %v", err)
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), dropID); err == nil {
		t.Fatal("drop doc should be deleted")
	}
}

func TestShouldSkipWebTombstone_partialCrawl(t *testing.T) {
	pool := tombstoneTestPool(t)
	q := db.New(pool)
	kid, k := insertFilesKnowledge(t, pool, "web")
	_ = insertDocWithURI(t, q, kid, "a.html", SourceURIForWeb("https://example.com/a"))
	_ = insertDocWithURI(t, q, kid, "b.html", SourceURIForWeb("https://example.com/b"))

	skip, err := shouldSkipWebTombstone(context.Background(), q, k, []string{"https://example.com/a"}, SyncWebJobArgs{
		PagesFetched: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !skip {
		t.Fatal("expected skip on partial crawl with >1 docs")
	}

	skip, err = shouldSkipWebTombstone(context.Background(), q, k, []string{
		"https://example.com/a", "https://example.com/b",
	}, SyncWebJobArgs{PagesFetched: 1})
	if err != nil {
		t.Fatal(err)
	}
	if skip {
		t.Fatal("should not skip when seen has multiple URLs")
	}
}

func testDriveServiceAccount() map[string]string {
	return map[string]string{
		"auth_provider_x509_cert_url": "https://www.googleapis.com/oauth2/v1/certs",
		"auth_uri":                    "https://accounts.google.com/o/oauth2/auth",
		"client_email":                "svc@proj.iam.gserviceaccount.com",
		"client_id":                   "123",
		"client_x509_cert_url":        "https://www.googleapis.com/robot/v1/metadata/x509/svc",
		"private_key":                 "-----BEGIN PRIVATE KEY-----\nabc\n-----END PRIVATE KEY-----\n",
		"private_key_id":              "keyid",
		"project_id":                  "proj",
		"token_uri":                   "https://oauth2.googleapis.com/token",
		"type":                        "service_account",
		"universe_domain":             "googleapis.com",
	}
}

func insertDriveKnowledge(t *testing.T, pool *pgxpool.Pool) (uuid.UUID, db.GratiaKnowledge) {
	t.Helper()
	ctx := context.Background()
	raw, err := MarshalDriveInlineConfig(testDriveServiceAccount())
	if err != nil {
		t.Fatal(err)
	}
	var kid uuid.UUID
	name := "tombstone-drive-" + uuid.New().String()[:8]
	err = pool.QueryRow(ctx, `
INSERT INTO gratia.knowledge (
  name, slug, source_type, status, drive_connection_mode, drive_inline_config, drive_folder_id
) VALUES ($1, $1, 'drive', 'ready', 'external_inline', $2::jsonb, 'root')
RETURNING id`, name, raw).Scan(&kid)
	if err != nil {
		t.Fatalf("insert drive knowledge: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.knowledge WHERE id = $1`, kid)
	})
	k, err := db.New(pool).GetKnowledgeByID(ctx, kid)
	if err != nil {
		t.Fatal(err)
	}
	return kid, k
}

func TestRunDriveTombstone_removesMissingFileIDs(t *testing.T) {
	prev := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prev) })

	pool := tombstoneTestPool(t)
	q := db.New(pool)
	kid, k := insertDriveKnowledge(t, pool)
	conn := &DriveConnection{InlineScopeID: kid}
	keepURI := SourceURIForDriveFile(conn, "file-keep")
	dropURI := SourceURIForDriveFile(conn, "file-drop")
	keepID := insertDocWithURI(t, q, kid, "keep.txt", keepURI)
	dropID := insertDocWithURI(t, q, kid, "drop.txt", dropURI)

	res, err := runDriveTombstone(context.Background(), q, k, []string{"file-keep"})
	if err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	if res.Tombstoned != 1 {
		t.Fatalf("tombstoned=%d want 1", res.Tombstoned)
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), keepID); err != nil {
		t.Fatalf("keep doc should remain: %v", err)
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), dropID); err == nil {
		t.Fatal("drop doc should be deleted")
	}
}

func TestRunMicrosoft365Tombstone_removesMissingItemIDs(t *testing.T) {
	prev := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prev) })

	pool := tombstoneTestPool(t)
	q := db.New(pool)
	kid, k := insertFilesKnowledge(t, pool, "microsoft365")
	conn := &Microsoft365Connection{InlineScopeID: kid}
	keepURI := SourceURIForMicrosoft365File(conn, "item-keep")
	dropURI := SourceURIForMicrosoft365File(conn, "item-drop")
	keepID := insertDocWithURI(t, q, kid, "keep.docx", keepURI)
	dropID := insertDocWithURI(t, q, kid, "drop.docx", dropURI)

	res, err := runMicrosoft365Tombstone(context.Background(), q, k, []string{"item-keep"})
	if err != nil {
		t.Fatalf("tombstone: %v", err)
	}
	if res.Tombstoned != 1 {
		t.Fatalf("tombstoned=%d want 1", res.Tombstoned)
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), keepID); err != nil {
		t.Fatalf("keep doc should remain: %v", err)
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), dropID); err == nil {
		t.Fatal("drop doc should be deleted")
	}
}
