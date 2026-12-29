package workspace

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/sandbox/operator"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestInternetPrivateSourcesExclusion(t *testing.T) {
	for _, src := range []string{
		`{"network":{"mode":"internet"},"sources":{"my_documents":true}}`,
		`{"network":{"mode":"internet"},"sources":{"knowledge_ids":["00000000-0000-0000-0000-000000000001"]}}`,
		`{"network":{"mode":"INTERNET"},"sources":{"data_product_ids":["00000000-0000-0000-0000-000000000002"]}}`,
	} {
		if err := ValidateInternetExclusion(ParseConfig([]byte(src))); err == nil {
			t.Fatalf("expected rejection for %s", src)
		}
	}
	for _, src := range []string{
		`{"network":{"mode":"internet"},"sources":{"attachments":true}}`,
		`{"network":{"mode":"none"},"sources":{"my_documents":true,"knowledge_ids":["00000000-0000-0000-0000-000000000001"]}}`,
	} {
		if err := ValidateInternetExclusion(ParseConfig([]byte(src))); err != nil {
			t.Fatalf("unexpected rejection for %s: %v", src, err)
		}
	}
	for in, want := range map[string]bool{"knowledge:x": true, "data_product:x": true, "my_documents": true, "00000000-0000-0000-0000-000000000001": true, "attachment:x": false, "attachments": false} {
		if got := privateInputsRequested([]string{in}); got != want {
			t.Fatalf("privateInputsRequested(%q)=%v want %v", in, got, want)
		}
	}
}

type noopRT struct{ operator.WorkspaceRuntime }

// TestHydrateInternetSessionSkipsPrivateSources needs DATABASE_URL.
func TestHydrateInternetSessionSkipsPrivateSources(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL required")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	q := db.New(pool)
	cfg := Config{Enabled: true, Network: NetworkConfig{Mode: NetworkModeInternet}, Sources: SourcesConfig{Attachments: true, MyDocuments: true, KnowledgeIDs: []string{uuid.NewString()}, DataProductIDs: []string{uuid.NewString()}}}
	snap, _ := json.Marshal(cfg)
	sess := db.GratiaAgentSandboxSession{ID: uuid.New(), ChatSessionID: uuid.New(), ConfigSnapshot: snap}

	if _, err := Hydrate(ctx, pool, q, noopRT{}, sess, db.GratiaAgent{}, uuid.New(), cfg, nil); err != nil {
		t.Fatalf("configured private sources must be skipped silently, got %v", err)
	}
	if _, err := Hydrate(ctx, pool, q, noopRT{}, sess, db.GratiaAgent{}, uuid.New(), cfg, []string{"attachment:x"}); err != nil {
		t.Fatalf("attachment inputs must be allowed, got %v", err)
	}
	if _, err := Hydrate(ctx, pool, q, noopRT{}, sess, db.GratiaAgent{}, uuid.New(), cfg, []string{"knowledge:" + uuid.NewString()}); !errors.Is(err, ErrInternetPrivateSources) {
		t.Fatalf("expected ErrInternetPrivateSources, got %v", err)
	}
	// A session created without internet keeps loading private sources even if the agent config now says internet.
	sess.ConfigSnapshot = []byte(`{"network":{"mode":"none"}}`)
	if _, err := Hydrate(ctx, pool, q, noopRT{}, sess, db.GratiaAgent{}, uuid.New(), cfg, []string{"knowledge:x"}); err != nil {
		t.Fatalf("none session must not be affected by internet rule, got %v", err)
	}
}
