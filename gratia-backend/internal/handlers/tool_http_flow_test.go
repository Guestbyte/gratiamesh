package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func seedToolHTTPEndpoint(t *testing.T, q *db.Queries, enabled bool) (db.GratiaTool, db.GratiaToolHTTPEndpoint) {
	t.Helper()
	initDB(t)
	ctx := context.Background()
	groups, err := q.ListToolGroups(ctx)
	if err != nil || len(groups) == 0 {
		t.Fatalf("list tool groups: %v (n=%d)", err, len(groups))
	}
	name := "thttp-test-" + uuid.NewString()[:8]
	tool, err := q.CreateTool(ctx, db.CreateToolParams{
		Name: name, ToolType: "mcp", Description: pgtype.Text{String: "test", Valid: true},
		Config: []byte(`{"mcp_server":"poc","mcp_tool":"add"}`), Enabled: true,
		GroupID: groups[0].ID, Tags: []string{},
	})
	if err != nil {
		t.Fatalf("create tool: %v", err)
	}
	t.Cleanup(func() { _ = q.DeleteTool(context.Background(), tool.ID) })

	root, err := q.GetUserByEmail(ctx, "root")
	if err != nil {
		t.Fatalf("root: %v", err)
	}
	ep, err := q.UpsertToolHTTPEndpoint(ctx, db.UpsertToolHTTPEndpointParams{
		ToolID: tool.ID, Enabled: enabled,
		RateLimitPerMinute: 60, MaxBodyBytes: 65536, TimeoutMs: 30000,
		IPAllowlist: nil,
		CreatedBy:   uuid.NullUUID{UUID: root.ID, Valid: true},
	})
	if err != nil {
		t.Fatalf("upsert endpoint: %v", err)
	}
	return tool, ep
}

func TestToolHTTPIdempotency_SaveReplayConflict(t *testing.T) {
	initDB(t)
	q := db.New(db.Pool)
	_, ep := seedToolHTTPEndpoint(t, q, true)

	body := []byte(`{"a":1}`)
	key := "idem-" + uuid.NewString()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/t/"+ep.ID.String(), bytes.NewReader(body))
	saveToolHTTPIdempotency(q, req, ep.ID, key, body, http.StatusOK, map[string]any{
		"ok": true, "tool": "x", "result": "cached",
	})

	rr := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/t/"+ep.ID.String(), bytes.NewReader(body))
	if !tryReplayToolHTTPIdempotency(rr, q, req2, ep.ID, key, body) {
		t.Fatal("expected replay")
	}
	if rr.Code != http.StatusOK {
		t.Fatalf("status=%d", rr.Code)
	}
	if rr.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatal("missing Idempotent-Replayed")
	}
	if !strings.Contains(rr.Body.String(), "cached") {
		t.Fatalf("body=%s", rr.Body.String())
	}

	rr3 := httptest.NewRecorder()
	other := []byte(`{"a":2}`)
	req3 := httptest.NewRequest(http.MethodPost, "/", bytes.NewReader(other))
	if !tryReplayToolHTTPIdempotency(rr3, q, req3, ep.ID, key, other) {
		t.Fatal("expected conflict return")
	}
	if rr3.Code != http.StatusConflict {
		t.Fatalf("status=%d body=%s", rr3.Code, rr3.Body.String())
	}
}

func TestToolHTTPKeys_CRUDAndAuth(t *testing.T) {
	initDB(t)
	q := db.New(db.Pool)
	tool, ep := seedToolHTTPEndpoint(t, q, true)
	root, err := q.GetUserByEmail(context.Background(), "root")
	if err != nil {
		t.Fatal(err)
	}

	// Create key via handler
	body := bytes.NewBufferString(`{"name":"ci-partner"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/tools/"+tool.ID.String()+"/http/keys", body)
	req = req.WithContext(auth.ContextWithUserID(req.Context(), root.ID))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", tool.ID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rr := httptest.NewRecorder()
	CreateToolHTTPKey(rr, req)
	if rr.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", rr.Code, rr.Body.String())
	}
	var created map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	plain, _ := created["api_key"].(string)
	keyID, _ := created["id"].(string)
	if !strings.HasPrefix(plain, "tk_") || keyID == "" {
		t.Fatalf("created=%v", created)
	}

	// List
	listReq := httptest.NewRequest(http.MethodGet, "/api/v1/tools/"+tool.ID.String()+"/http/keys", nil)
	listReq = listReq.WithContext(auth.ContextWithUserID(listReq.Context(), root.ID))
	listReq = listReq.WithContext(context.WithValue(listReq.Context(), chi.RouteCtxKey, rctx))
	listRR := httptest.NewRecorder()
	ListToolHTTPKeys(listRR, listReq)
	if listRR.Code != http.StatusOK {
		t.Fatalf("list status=%d", listRR.Code)
	}
	if strings.Contains(listRR.Body.String(), `"api_key"`) {
		t.Fatal("list must not leak plaintext")
	}

	// Resolve + middleware
	authz, err := auth.ResolveToolHTTPKey(context.Background(), q, plain)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if authz.EndpointID != ep.ID {
		t.Fatalf("endpoint=%s want %s", authz.EndpointID, ep.ID)
	}

	var reached bool
	h := auth.APIKeyOnlyMiddleware(q)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		id, ok := auth.ToolHTTPEndpointIDFromContext(r.Context())
		if !ok || id != ep.ID {
			t.Errorf("endpoint ctx=%v ok=%v", id, ok)
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mwReq := httptest.NewRequest(http.MethodPost, "/api/v1/t/"+ep.ID.String(), nil)
	mwReq.Header.Set("Authorization", "Bearer "+plain)
	mwRR := httptest.NewRecorder()
	h.ServeHTTP(mwRR, mwReq)
	if !reached || mwRR.Code != http.StatusNoContent {
		t.Fatalf("mw status=%d reached=%v", mwRR.Code, reached)
	}

	// Wrong endpoint binding → 403 before MCP invoke
	otherID := uuid.New()
	invReq := httptest.NewRequest(http.MethodPost, "/api/v1/t/"+otherID.String(), bytes.NewReader([]byte(`{}`)))
	invReq = invReq.WithContext(auth.ContextWithUserID(invReq.Context(), root.ID))
	invReq = invReq.WithContext(auth.WithToolHTTPEndpointID(invReq.Context(), ep.ID))
	invRctx := chi.NewRouteContext()
	invRctx.URLParams.Add("id", otherID.String())
	invReq = invReq.WithContext(context.WithValue(invReq.Context(), chi.RouteCtxKey, invRctx))
	invRR := httptest.NewRecorder()
	ToolHTTPInvoke(invRR, invReq)
	if invRR.Code != http.StatusNotFound && invRR.Code != http.StatusForbidden {
		// otherID has no endpoint → 404; if we used a real different endpoint it'd be 403.
		t.Fatalf("invoke status=%d body=%s", invRR.Code, invRR.Body.String())
	}

	// Explicit forbidden path: seed second endpoint, bind key to first, invoke second
	_, ep2 := seedToolHTTPEndpoint(t, q, true)
	forbidReq := httptest.NewRequest(http.MethodPost, "/api/v1/t/"+ep2.ID.String(), bytes.NewReader([]byte(`{}`)))
	forbidReq = forbidReq.WithContext(auth.ContextWithUserID(forbidReq.Context(), root.ID))
	forbidReq = forbidReq.WithContext(auth.WithToolHTTPEndpointID(forbidReq.Context(), ep.ID))
	frctx := chi.NewRouteContext()
	frctx.URLParams.Add("id", ep2.ID.String())
	forbidReq = forbidReq.WithContext(context.WithValue(forbidReq.Context(), chi.RouteCtxKey, frctx))
	forbidRR := httptest.NewRecorder()
	ToolHTTPInvoke(forbidRR, forbidReq)
	if forbidRR.Code != http.StatusForbidden {
		t.Fatalf("forbid status=%d body=%s", forbidRR.Code, forbidRR.Body.String())
	}

	// Revoke
	kid := uuid.MustParse(keyID)
	revReq := httptest.NewRequest(http.MethodDelete, "/api/v1/tools/"+tool.ID.String()+"/http/keys/"+kid.String(), nil)
	revReq = revReq.WithContext(auth.ContextWithUserID(revReq.Context(), root.ID))
	revRctx := chi.NewRouteContext()
	revRctx.URLParams.Add("id", tool.ID.String())
	revRctx.URLParams.Add("keyId", kid.String())
	revReq = revReq.WithContext(context.WithValue(revReq.Context(), chi.RouteCtxKey, revRctx))
	revRR := httptest.NewRecorder()
	RevokeToolHTTPKey(revRR, revReq)
	if revRR.Code != http.StatusOK {
		t.Fatalf("revoke status=%d body=%s", revRR.Code, revRR.Body.String())
	}
	if _, err := auth.ResolveToolHTTPKey(context.Background(), q, plain); err == nil {
		t.Fatal("revoked key must fail resolve")
	}
}

func TestCreateToolHTTPKey_RequiresEnabled(t *testing.T) {
	initDB(t)
	q := db.New(db.Pool)
	tool, _ := seedToolHTTPEndpoint(t, q, false)
	root, err := q.GetUserByEmail(context.Background(), "root")
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/", bytes.NewBufferString(`{"name":"x"}`))
	req = req.WithContext(auth.ContextWithUserID(req.Context(), root.ID))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", tool.ID.String())
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	rr := httptest.NewRecorder()
	CreateToolHTTPKey(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status=%d body=%s", rr.Code, rr.Body.String())
	}
}
