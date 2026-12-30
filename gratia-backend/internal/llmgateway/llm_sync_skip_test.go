package llmgateway

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"gratia/internal/db"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestSyncAllLLMsSkipsNonSyncableModels(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	require.NoError(t, err)
	defer pool.Close()
	tx, err := pool.Begin(ctx)
	require.NoError(t, err)
	defer tx.Rollback(ctx)
	q := db.New(tx)

	active, disabled := "skip-test-active", "skip-test-disabled"
	for name, enabled := range map[string]bool{active: true, disabled: false} {
		_, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
			Name: name, Kind: "openai", Config: []byte("{}"), Enabled: enabled,
			Upstream: UpstreamBifrost, APIKey: pgtype.Text{String: "test-key", Valid: true},
		})
		require.NoError(t, err)
	}
	// Isolate this test from other local fixtures; everything is rolled back.
	_, err = tx.Exec(ctx, "UPDATE gratia.llms SET provider = $1", disabled)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, "UPDATE gratia.llm_providers SET enabled = false WHERE name <> $1", active)
	require.NoError(t, err)

	rows := []db.CreateLLMParams{
		{Name: "skip-test-good", Provider: active, ModelName: "model", Enabled: true},
		{Name: "skip-test-empty", Provider: "", ModelName: "model"},
		{Name: "skip-test-disabled", Provider: disabled, ModelName: "model", Enabled: true},
		{Name: "skip-test-pool", Provider: "gratia", ModelName: "auto", Enabled: true},
		{Name: "skip-test-route", Provider: active, ModelName: "auto", Enabled: true, Extra: []byte(`{"gm":{"route":{}}}`)},
	}
	ids := map[string]string{}
	for _, row := range rows {
		llm, err := q.CreateLLM(ctx, row)
		require.NoError(t, err)
		ids[row.Name] = llm.ID.String()
	}

	var mu sync.Mutex
	var calls []string
	fail := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		call := r.Method + " " + r.URL.Path
		if r.URL.Path == "/api/providers" && r.Method == http.MethodPost {
			var spec ProviderSpec
			_ = json.NewDecoder(r.Body).Decode(&spec)
			call += " " + spec.Provider
			calls = append(calls, call)
			if fail {
				http.Error(w, "bad request", http.StatusBadRequest)
				return
			}
			w.WriteHeader(http.StatusConflict)
			return
		}
		calls = append(calls, call)
		if r.Method == http.MethodGet {
			fmt.Fprint(w, `{"keys":[]}`)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()
	client := NewBifrostClient(server.URL).(*BifrostClient)

	_, err = client.ReconcileAll(ctx, q)
	require.NoError(t, err)
	res, err := client.SyncAllLLMs(ctx, q, SyncAllLLMsOptions{SkipUnchanged: true, Concurrency: 1})
	require.NoError(t, err)
	require.Equal(t, 1, res.Synced)
	require.Equal(t, res.Total-1, res.Skipped)

	mu.Lock()
	joined := strings.Join(calls, ";")
	count := len(calls)
	mu.Unlock()
	require.Contains(t, joined, "/api/providers/"+active+"/keys/"+ids["skip-test-good"])
	require.NotContains(t, joined, "/api/providers//")
	require.NotContains(t, joined, disabled)
	require.NotContains(t, joined, "/api/providers/gratia")

	require.Error(t, client.EnsureProvider(ctx, ProviderSpec{}))
	require.Error(t, client.DeleteProvider(ctx, ""))
	_, err = client.listProviderKeys(ctx, "")
	require.Error(t, err)
	require.NoError(t, client.DeleteLLMFromBifrost(ctx, db.GratiaLLM{}))
	mu.Lock()
	require.Equal(t, count, len(calls))
	fail = true
	mu.Unlock()

	// Real provider failures must still fail the job.
	_, err = tx.Exec(ctx, "DELETE FROM gratia.bifrost_sync_state WHERE entity_id = $1", ids["skip-test-good"])
	require.NoError(t, err)
	_, err = client.SyncAllLLMs(ctx, q, SyncAllLLMsOptions{SkipUnchanged: true, Concurrency: 1})
	require.Error(t, err)
}
