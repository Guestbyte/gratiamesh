package eval_test

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gratia/internal/db"
	"gratia/internal/eval"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(pool.Close)
	if err := pool.Ping(ctx); err != nil {
		t.Skipf("postgres ping: %v", err)
	}
	var exists bool
	if err := pool.QueryRow(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM information_schema.tables
			WHERE table_schema = 'gratia' AND table_name = 'eval_datasets'
		)`).Scan(&exists); err != nil || !exists {
		t.Skipf("eval_datasets missing (run migrations): exists=%v err=%v", exists, err)
	}
	return pool
}

func TestPublishVersion_Integration(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()
	q := db.New(pool)

	user, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Skipf("root user: %v", err)
	}

	name := "test-eval-" + uuid.New().String()[:8]
	ds, err := q.CreateEvalDataset(ctx, db.CreateEvalDatasetParams{
		Name:        name,
		Description: "integration",
		CreatedBy:   user.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteEvalDataset(context.Background(), ds.ID) })

	fixture := acmeFAQFixture(t)
	cases, err := eval.ParseImport(strings.NewReader(fixture), "application/x-ndjson", "acme-faq-v1.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := eval.NormalizeCases(cases)
	if err != nil {
		t.Fatal(err)
	}

	res, err := eval.PublishVersion(ctx, pool, eval.PublishParams{
		DatasetID:   ds.ID,
		PublishedBy: user.ID,
		Stage:       "seed",
		Tag:         "baseline",
		Rows:        rows,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Version.Version != 1 || res.Rows != len(rows) {
		t.Fatalf("version=%d rows=%d want 1/%d", res.Version.Version, res.Rows, len(rows))
	}
	if res.Version.Checksum == "" {
		t.Fatal("empty checksum")
	}

	res2, err := eval.PublishVersion(ctx, pool, eval.PublishParams{
		DatasetID:   ds.ID,
		PublishedBy: user.ID,
		Stage:       "curated",
		Rows:        rows[:2],
	})
	if err != nil {
		t.Fatal(err)
	}
	if res2.Version.Version != 2 {
		t.Fatalf("version=%d want 2", res2.Version.Version)
	}

	listed, err := q.ListEvalDatasetVersions(ctx, ds.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 2 {
		t.Fatalf("versions=%d", len(listed))
	}

	page, err := q.ListEvalDatasetRows(ctx, db.ListEvalDatasetRowsParams{
		DatasetVersionID: res.Version.ID,
		Limit:            10,
		Offset:           0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(page) != len(rows) {
		t.Fatalf("page rows=%d want %d", len(page), len(rows))
	}

	count, err := q.CountEvalDatasetRows(ctx, res.Version.ID)
	if err != nil {
		t.Fatal(err)
	}
	if count != int64(len(rows)) {
		t.Fatalf("count=%d", count)
	}
}

func acmeFAQFixture(t *testing.T) string {
	t.Helper()
	_, thisFile, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	root := filepath.Clean(filepath.Join(filepath.Dir(thisFile), "..", "..", ".."))
	path := filepath.Join(root, "fixtures", "eval", "acme-faq-v1.jsonl")
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return string(b)
}
