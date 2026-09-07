package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func openAuthTestDB(t *testing.T) *db.Queries {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratia:gratia@localhost:5432/gratia?sslmode=disable&search_path=gratia,public"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		t.Skipf("postgres unavailable: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return db.New(pool)
}

func TestResolveToolHTTPKey_andMiddleware(t *testing.T) {
	q := openAuthTestDB(t)
	ctx := context.Background()

	groups, err := q.ListToolGroups(ctx)
	if err != nil || len(groups) == 0 {
		t.Fatalf("groups: %v", err)
	}
	tool, err := q.CreateTool(ctx, db.CreateToolParams{
		Name: "tk-auth-" + uuid.NewString()[:8], ToolType: "mcp",
		Description: pgtype.Text{String: "t", Valid: true},
		Config:      []byte(`{}`), Enabled: true, GroupID: groups[0].ID, Tags: []string{},
	})
	if err != nil {
		t.Fatalf("tool: %v", err)
	}
	t.Cleanup(func() { _ = q.DeleteTool(context.Background(), tool.ID) })

	root, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Fatal(err)
	}
	ep, err := q.UpsertToolHTTPEndpoint(ctx, db.UpsertToolHTTPEndpointParams{
		ToolID: tool.ID, Enabled: true,
		RateLimitPerMinute: 60, MaxBodyBytes: 65536, TimeoutMs: 30000,
		CreatedBy: uuid.NullUUID{UUID: root.ID, Valid: true},
	})
	if err != nil {
		t.Fatalf("endpoint: %v", err)
	}

	plain, prefix, hash, err := GenerateToolHTTPKey()
	if err != nil {
		t.Fatal(err)
	}
	row, err := q.CreateToolHTTPKey(ctx, db.CreateToolHTTPKeyParams{
		EndpointID: ep.ID, Name: "auth-test", KeyPrefix: prefix, KeyHash: hash,
		CreatedBy: uuid.NullUUID{UUID: root.ID, Valid: true},
	})
	if err != nil {
		t.Fatalf("create key: %v", err)
	}

	if _, err := ResolveToolHTTPKey(ctx, q, "sl_not_a_tk"); err == nil {
		t.Fatal("expected format error")
	}
	if _, err := ResolveToolHTTPKey(ctx, q, "tk_deadbeef"); err == nil {
		t.Fatal("expected invalid key")
	}

	authz, err := ResolveToolHTTPKey(ctx, q, plain)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if authz.Key.ID != row.ID || authz.EndpointID != ep.ID || authz.UserID != root.ID {
		t.Fatalf("%+v", authz)
	}

	var hit bool
	h := APIKeyOnlyMiddleware(q)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		if id, ok := ToolHTTPKeyIDFromContext(r.Context()); !ok || id != row.ID {
			t.Errorf("key ctx")
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	req := httptest.NewRequest(http.MethodPost, "/", nil)
	req.Header.Set("Authorization", "Bearer "+plain)
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	if !hit || rr.Code != http.StatusNoContent {
		t.Fatalf("mw code=%d hit=%v", rr.Code, hit)
	}

	_, _ = q.RevokeToolHTTPKey(ctx, db.RevokeToolHTTPKeyParams{ID: row.ID, EndpointID: ep.ID})
	if _, err := ResolveToolHTTPKey(ctx, q, plain); err == nil {
		t.Fatal("revoked must fail")
	}
	if !strings.HasPrefix(plain, ToolHTTPKeyPrefix) {
		t.Fatal(plain)
	}
}

func TestOptionalExpiresAt(t *testing.T) {
	if OptionalExpiresAt(nil).Valid {
		t.Fatal("nil")
	}
	fut := time.Now().UTC().Add(time.Hour)
	got := OptionalExpiresAt(&fut)
	if !got.Valid || !got.Time.Equal(fut) {
		t.Fatalf("%v", got)
	}
}
