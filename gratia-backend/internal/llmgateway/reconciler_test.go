package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func setupTestDB(t *testing.T) (*db.Queries, context.Context) {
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
		t.Skipf("postgres unavailable: %v", err)
	}
	// Registered first → runs last (LIFO), after any row-cleanup callbacks below.
	t.Cleanup(func() { pool.Close() })
	return db.New(pool), context.Background()
}

// cleanupProvider registers a t.Cleanup that deletes the given provider, logging
// (but not failing) on error. Keeps the test DB free of orphan fixtures.
func cleanupProvider(t *testing.T, q *db.Queries, id uuid.UUID) {
	t.Helper()
	t.Cleanup(func() {
		if err := q.DeleteLLMProvider(context.Background(), id); err != nil {
			t.Logf("cleanup DeleteLLMProvider(%s): %v", id, err)
		}
	})
}

func TestReconcileAll(t *testing.T) {
	q, ctx := setupTestDB(t)

	name := fmt.Sprintf("reconcile-test-%d", time.Now().UnixNano())
	config, _ := json.Marshal(map[string]interface{}{"api_key": "test"})

	provider, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:     name,
		Kind:     "openai",
		Config:   config,
		Enabled:  true,
		Upstream: UpstreamBifrost,
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	cleanupProvider(t, q, provider.ID)

	callCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if r.URL.Path == "/api/providers" && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL).(*BifrostClient)

	statuses, err := client.ReconcileAll(ctx, q)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	found := false
	for _, s := range statuses {
		if s.Name == name && s.Healthy {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected healthy %s provider, got %+v", name, statuses)
	}
}

func TestReconcileProvider(t *testing.T) {
	q, ctx := setupTestDB(t)

	name := fmt.Sprintf("single-reconcile-%d", time.Now().UnixNano())
	config, _ := json.Marshal(map[string]interface{}{"api_key": "test"})

	provider, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:     name,
		Kind:     "openai",
		Config:   config,
		Enabled:  true,
		Upstream: UpstreamBifrost,
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	cleanupProvider(t, q, provider.ID)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/providers" && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL).(*BifrostClient)

	status, err := client.Reconcile(ctx, q, provider.ID)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if status.Name != name {
		t.Fatalf("expected %s, got %s", name, status.Name)
	}
	if !status.Healthy {
		t.Fatalf("expected healthy")
	}
}

func TestReconcileSkipsDirectProvider(t *testing.T) {
	q, ctx := setupTestDB(t)
	name := fmt.Sprintf("reconcile-direct-%d", time.Now().UnixNano())
	provider, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:     name,
		Kind:     "openrouter",
		Config:   []byte("{}"),
		Enabled:  true,
		Upstream: UpstreamDirect,
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	cleanupProvider(t, q, provider.ID)

	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		called = true
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL).(*BifrostClient)
	status, err := client.Reconcile(ctx, q, provider.ID)
	if err != nil {
		t.Fatal(err)
	}
	if called {
		t.Fatal("direct provider must not be pushed to bifrost")
	}
	if !status.Healthy || status.Name != name {
		t.Fatalf("%+v", status)
	}
}

func TestReconcileAllSetsLastSynced(t *testing.T) {
	q, ctx := setupTestDB(t)

	name := fmt.Sprintf("reconcile-synced-%d", time.Now().UnixNano())
	config, _ := json.Marshal(map[string]interface{}{"api_key": "test"})

	provider, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:     name,
		Kind:     "openai",
		Config:   config,
		Enabled:  true,
		Upstream: UpstreamBifrost,
	})
	if err != nil {
		t.Fatalf("create provider: %v", err)
	}
	cleanupProvider(t, q, provider.ID)

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/providers" && r.Method == http.MethodPost {
			w.WriteHeader(http.StatusCreated)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	client := NewBifrostClient(server.URL).(*BifrostClient)

	statuses, err := client.ReconcileAll(ctx, q)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}

	found := false
	for _, s := range statuses {
		if s.Name == name && s.Healthy {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected healthy provider")
	}

	updated, err := q.GetLLMProviderByID(ctx, provider.ID)
	if err != nil {
		t.Fatalf("get provider: %v", err)
	}
	if !updated.LastSyncedAt.Valid {
		t.Fatalf("expected last_synced_at to be set")
	}
}
