package server

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	gratiamiddleware "gratia/internal/middleware"
	"gratia/internal/rbac"
	"gratia/internal/resourceacl"

	"github.com/google/uuid"
)

func setupE2EServer(t *testing.T) (*Server, *auth.TokenService) {
	t.Helper()
	if os.Getenv("DATABASE_URL") == "" {
		t.Setenv("DATABASE_URL", "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public")
	}
	secret := "test-jwt-secret-with-more-than-32-chars-for-e2e-suite-9876543210"
	t.Setenv("JWT_SECRET", secret)
	if err := db.Connect(); err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := db.Pool.Ping(context.Background()); err != nil {
		t.Skipf("postgres ping failed: %v", err)
	}
	srv := New()
	ts, err := auth.NewTokenService(secret)
	if err != nil {
		t.Fatalf("token svc: %v", err)
	}
	return srv, ts
}

func doJSONReq(t *testing.T, h http.Handler, method, path, bearer, origin string, body any, extraHeaders map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		switch v := body.(type) {
		case string:
			rdr = strings.NewReader(v)
		case []byte:
			rdr = bytes.NewReader(v)
		default:
			b, err := json.Marshal(v)
			if err != nil {
				t.Fatalf("marshal body: %v", err)
			}
			rdr = bytes.NewReader(b)
		}
	}
	req := httptest.NewRequest(method, path, rdr)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}
	rr := httptest.NewRecorder()
	h.ServeHTTP(rr, req)
	return rr
}

func TestGovernedDPAPI_OAuthPKCE_CORS_And_MCP_E2E(t *testing.T) {
	srv, tokenSvc := setupE2EServer(t)
	h := srv.Router()
	ctx := context.Background()
	q := db.New(db.Pool)

	suffix := uuid.NewString()[:8]
	var adminID, euUserID uuid.UUID
	if err := db.Pool.QueryRow(ctx,
		"INSERT INTO gratia.users (email, name, password_hash, role, enabled) VALUES ($1, 'Admin E2E', 'x', 'admin', true) RETURNING id",
		"admin-"+suffix+"@e2e.test",
	).Scan(&adminID); err != nil {
		t.Fatalf("insert admin: %v", err)
	}
	if err := db.Pool.QueryRow(ctx,
		"INSERT INTO gratia.users (email, name, password_hash, role, enabled) VALUES ($1, 'EU User', 'x', 'user', true) RETURNING id",
		"eu-"+suffix+"@e2e.test",
	).Scan(&euUserID); err != nil {
		t.Fatalf("insert eu user: %v", err)
	}

	var euRoleID, adminRoleID uuid.UUID
	if err := db.Pool.QueryRow(ctx,
		"INSERT INTO gratia.roles (name, description) VALUES ($1, 'e2e eu') RETURNING id",
		"e2e_eu_"+suffix,
	).Scan(&euRoleID); err != nil {
		t.Fatalf("create eu role: %v", err)
	}
	for _, perm := range []string{"data_products.records_read", "data_products.records_write", "knowledge.read"} {
		_, _ = db.Pool.Exec(ctx, "INSERT INTO gratia.role_permissions (role_id, permission_id) SELECT $1, id FROM gratia.permissions WHERE code = $2 ON CONFLICT DO NOTHING", euRoleID, perm)
	}
	_, _ = db.Pool.Exec(ctx, "INSERT INTO gratia.user_roles (user_id, role_id) VALUES ($1, $2)", euUserID, euRoleID)

	if err := db.Pool.QueryRow(ctx,
		"INSERT INTO gratia.roles (name, description) VALUES ($1, 'e2e admin') RETURNING id",
		"e2e_admin_"+suffix,
	).Scan(&adminRoleID); err != nil {
		t.Fatalf("create admin role: %v", err)
	}
	for _, perm := range []string{"settings.manage", "rbac.manage", "data_products.records_read", "data_products.records_write", "knowledge.read", "knowledge.update"} {
		_, _ = db.Pool.Exec(ctx, "INSERT INTO gratia.role_permissions (role_id, permission_id) SELECT $1, id FROM gratia.permissions WHERE code = $2 ON CONFLICT DO NOTHING", adminRoleID, perm)
	}
	_, _ = db.Pool.Exec(ctx, "INSERT INTO gratia.user_roles (user_id, role_id) VALUES ($1, $2)", adminID, adminRoleID)
	rbac.Shared(q).InvalidateAll()

	rel := "dp_e2e_" + strings.ReplaceAll(suffix, "-", "")
	schema := dataproducts.AttributeSchema{
		Version: 1,
		Fields: []dataproducts.AttributeField{
			{Name: "region", Type: "text", Required: true, Index: "btree"},
			{Name: "email", Type: "text", PIIHandling: "mask"},
			{Name: "amount", Type: "int", Index: "btree"},
		},
	}
	schemaRaw, _ := dataproducts.MarshalAttributeSchema(schema)
	if err := dataproducts.CreateRecordsTable(ctx, db.Pool, rel, schema); err != nil {
		t.Fatalf("CreateRecordsTable: %v", err)
	}
	var dpID uuid.UUID
	if err := db.Pool.QueryRow(ctx, `
		INSERT INTO gratia.data_products (name, display_name, description, status, owner_user_id, records_enabled, records_relation, attribute_schema, source_type, consumption_policy, validation_status)
		VALUES ($1, $1, 'E2E DP', 'production', $2, true, $3, $4, 'knowledge', 'warn', 'passed')
		RETURNING id`,
		"E2E Customers "+suffix, adminID, "gratia_records."+rel, schemaRaw,
	).Scan(&dpID); err != nil {
		t.Fatalf("insert dp: %v", err)
	}
	if _, err := db.Pool.Exec(ctx, `
		INSERT INTO gratia.data_product_row_rules (data_product_id, subject_type, subject_id, column_name, operator, value)
		VALUES ($1, 'user', $2, 'region', 'eq', 'ES')`,
		dpID, euUserID,
	); err != nil {
		t.Fatalf("insert row rule: %v", err)
	}

	_, _ = db.Pool.Exec(ctx, "INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) VALUES ('data_product', $1, 'user', $2, 'write') ON CONFLICT DO NOTHING", dpID, euUserID)
	resourceacl.InvalidateResourceACL(resourceacl.TypeDataProduct, dpID)
	adminStore := dataproducts.RecordStore{Pool: db.Pool, Relation: rel, Schema: schema}
	if _, err := adminStore.UpsertRecord(ctx, "es-1", map[string]any{"region": "ES", "email": "ana@acme.com", "amount": 100}, "api", nil, &adminID); err != nil {
		t.Fatalf("seed es-1: %v", err)
	}
	if _, err := adminStore.UpsertRecord(ctx, "us-1", map[string]any{"region": "US", "email": "bob@acme.com", "amount": 250}, "api", nil, &adminID); err != nil {
		t.Fatalf("seed us-1: %v", err)
	}

	t.Cleanup(func() {
		_, _ = db.Pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS gratia_records.%q", rel))
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.data_products WHERE id = $1", dpID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.oauth_clients WHERE created_by = $1", adminID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id IN ($1, $2)", adminID, euUserID)
		_, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.roles WHERE id IN ($1, $2)", euRoleID, adminRoleID)
		gratiamiddleware.InvalidateCORSOriginsCache()
		auth.InvalidateAPIKeyCache()
	})

	adminJWT, err := tokenSvc.GenerateToken(adminID, "admin-"+suffix+"@e2e.test", "admin", time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	euJWT, err := tokenSvc.GenerateToken(euUserID, "eu-"+suffix+"@e2e.test", "user", time.Hour)
	if err != nil {
		t.Fatal(err)
	}

	t.Run("Phase0_RedTeam_HTTP", func(t *testing.T) {
		rr := doJSONReq(t, h, http.MethodPatch, "/api/v1/data-products/"+dpID.String()+"/records/es-1", euJWT, "", map[string]any{
			"values": map[string]any{"email": "a***@acme.com"},
		}, nil)
		if rr.Code != http.StatusForbidden || !strings.Contains(rr.Body.String(), "masked_column_write_forbidden") {
			t.Fatalf("expected 403 masked_column_write_forbidden, got %d %s", rr.Code, rr.Body.String())
		}

		rr = doJSONReq(t, h, http.MethodPatch, "/api/v1/data-products/"+dpID.String()+"/records/es-1", euJWT, "", map[string]any{
			"values": map[string]any{"region": "US"},
		}, nil)
		if rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 RLS escape, got %d %s", rr.Code, rr.Body.String())
		}

		rr = doJSONReq(t, h, http.MethodPost, "/api/v1/data-products/"+dpID.String()+"/records", euJWT, "", map[string]any{
			"external_key": "es-bad",
			"values":       map[string]any{"amount": "not-an-int"},
		}, nil)
		if rr.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 schema validation, got %d %s", rr.Code, rr.Body.String())
		}

		big := `{"external_key":"es-big","values":{"region":"ES","notes":"` + strings.Repeat("A", (1<<20)+1024) + `"}}`
		rr = doJSONReq(t, h, http.MethodPost, "/api/v1/data-products/"+dpID.String()+"/records", euJWT, "", big, nil)
		if rr.Code != http.StatusRequestEntityTooLarge {
			t.Fatalf("expected 413 payload too large, got %d %s", rr.Code, rr.Body.String())
		}

		rrGet := doJSONReq(t, h, http.MethodGet, "/api/v1/data-products/"+dpID.String()+"/records/es-1", euJWT, "", nil, nil)
		if rrGet.Code != http.StatusOK {
			t.Fatalf("GET es-1: %d %s", rrGet.Code, rrGet.Body.String())
		}
		etag := rrGet.Header().Get("ETag")
		if etag == "" {
			t.Fatal("expected ETag header on GET")
		}
		rr412 := doJSONReq(t, h, http.MethodPatch, "/api/v1/data-products/"+dpID.String()+"/records/es-1", euJWT, "", map[string]any{
			"values": map[string]any{"amount": 150},
		}, map[string]string{"If-Match": `"wrong-etag"`})
		if rr412.Code != http.StatusPreconditionFailed {
			t.Fatalf("expected 412 on stale If-Match, got %d %s", rr412.Code, rr412.Body.String())
		}
		rr200 := doJSONReq(t, h, http.MethodPatch, "/api/v1/data-products/"+dpID.String()+"/records/es-1", euJWT, "", map[string]any{
			"values": map[string]any{"amount": 150},
		}, map[string]string{"If-Match": etag})
		if rr200.Code != http.StatusOK || rr200.Header().Get("ETag") == etag {
			t.Fatalf("expected 200 with updated ETag, got %d", rr200.Code)
		}

		rrIns := doJSONReq(t, h, http.MethodPost, "/api/v1/data-products/"+dpID.String()+"/records", euJWT, "", map[string]any{
			"external_key": "es-del",
			"values":       map[string]any{"region": "ES", "amount": 10},
		}, nil)
		if rrIns.Code != http.StatusOK {
			t.Fatalf("insert es-del: %d %s", rrIns.Code, rrIns.Body.String())
		}
		rrDel := doJSONReq(t, h, http.MethodDelete, "/api/v1/data-products/"+dpID.String()+"/records/es-del", euJWT, "", nil, nil)
		if rrDel.Code != http.StatusNoContent {
			t.Fatalf("delete es-del: %d %s", rrDel.Code, rrDel.Body.String())
		}
		rrPatchDel := doJSONReq(t, h, http.MethodPatch, "/api/v1/data-products/"+dpID.String()+"/records/es-del", euJWT, "", map[string]any{
			"values": map[string]any{"amount": 20},
		}, nil)
		if rrPatchDel.Code != http.StatusNotFound {
			t.Fatalf("expected 404 patching soft-deleted row, got %d %s", rrPatchDel.Code, rrPatchDel.Body.String())
		}

		_, _ = db.Pool.Exec(ctx, "UPDATE gratia.data_products SET consumption_policy = 'refuse', validation_status = 'failed' WHERE id = $1", dpID)
		rrRef := doJSONReq(t, h, http.MethodGet, "/api/v1/data-products/"+dpID.String()+"/records", euJWT, "", nil, nil)
		if rrRef.Code != http.StatusConflict || !strings.Contains(rrRef.Body.String(), "data_contract_failed") {
			t.Fatalf("expected 409 data_contract_failed, got %d %s", rrRef.Code, rrRef.Body.String())
		}
		_, _ = db.Pool.Exec(ctx, "UPDATE gratia.data_products SET consumption_policy = 'warn', validation_status = 'passed' WHERE id = $1", dpID)
	})

	t.Run("Phase1_Aggregate_ScopedAPIKeys_OpenAPI", func(t *testing.T) {
		rrAgg := doJSONReq(t, h, http.MethodPost, "/api/v1/data-products/"+dpID.String()+"/aggregate", euJWT, "", map[string]any{
			"op": "sum", "field": "amount", "group_by": "region",
		}, nil)
		if rrAgg.Code != http.StatusOK || !strings.Contains(rrAgg.Body.String(), "ES") || strings.Contains(rrAgg.Body.String(), "US") {
			t.Fatalf("aggregate unexpected: %d %s", rrAgg.Code, rrAgg.Body.String())
		}

		rrKey := doJSONReq(t, h, http.MethodPost, "/api/v1/auth/api-keys", euJWT, "", map[string]any{
			"name":           "ro-key",
			"scopes":         []string{"dp:read"},
			"allowed_dp_ids": []string{dpID.String()},
			"expires_at":     time.Now().Add(time.Hour).UTC().Format(time.RFC3339),
		}, nil)
		if rrKey.Code != http.StatusCreated {
			t.Fatalf("create scoped key: %d %s", rrKey.Code, rrKey.Body.String())
		}
		var keyResp struct {
			ID     string `json:"id"`
			APIKey string `json:"api_key"`
		}
		_ = json.Unmarshal(rrKey.Body.Bytes(), &keyResp)

		if rr := doJSONReq(t, h, http.MethodGet, "/api/v1/data-products/"+dpID.String()+"/records", keyResp.APIKey, "", nil, nil); rr.Code != http.StatusOK {
			t.Fatalf("scoped read key should succeed: %d %s", rr.Code, rr.Body.String())
		}
		if rr := doJSONReq(t, h, http.MethodPost, "/api/v1/data-products/"+dpID.String()+"/records", keyResp.APIKey, "", map[string]any{
			"external_key": "es-no", "values": map[string]any{"region": "ES"},
		}, nil); rr.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for dp:read key writing, got %d %s", rr.Code, rr.Body.String())
		}

		expPlain, expHash, _ := auth.GenerateUserAPIKey()
		_, _ = db.Pool.Exec(ctx,
			"INSERT INTO gratia.api_keys (user_id, key_hash, name, enabled, expires_at) VALUES ($1, $2, 'expired', true, $3)",
			euUserID, expHash, time.Now().Add(-time.Minute),
		)
		if rr := doJSONReq(t, h, http.MethodGet, "/api/v1/data-products/"+dpID.String()+"/records", expPlain, "", nil, nil); rr.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 for expired api key, got %d %s", rr.Code, rr.Body.String())
		}

		rrSpec := doJSONReq(t, h, http.MethodGet, "/openapi.json", "", "", nil, nil)
		if rrSpec.Code != http.StatusOK {
			t.Fatalf("openapi.json: %d", rrSpec.Code)
		}
		specBody := rrSpec.Body.String()
		for _, path := range []string{
			"/api/v1/data-products/{id}/records",
			"/api/v1/data-products/{id}/aggregate",
			"/api/v1/data-products/{id}/query",
			"/api/v1/knowledge/catalog/glossary",
			"/api/v1/oauth/token",
			"/api/v1/mcp",
		} {
			if !strings.Contains(specBody, path) {
				t.Fatalf("OpenAPI spec missing route %s", path)
			}
		}
	})

	t.Run("Phase2_3_SimulatedExternalSPA_OAuthPKCE_CORS_MCP", func(t *testing.T) {
		spaOrigin := "https://spa-" + suffix + ".cliente.test"
		redirectURI := spaOrigin + "/callback"

		rrMeta := doJSONReq(t, h, http.MethodGet, "/.well-known/oauth-authorization-server", "", "", nil, nil)
		if rrMeta.Code != http.StatusOK || !strings.Contains(rrMeta.Body.String(), "S256") {
			t.Fatalf("oauth metadata: %d %s", rrMeta.Code, rrMeta.Body.String())
		}

		rrClient := doJSONReq(t, h, http.MethodPost, "/api/v1/admin/oauth-clients", adminJWT, "", map[string]any{
			"name":            "External Client SPA",
			"redirect_uris":   []string{redirectURI},
			"allowed_origins": []string{spaOrigin},
			"allowed_scopes":  []string{"openid", "profile", "dp:read", "glossary:read", "mcp"},
		}, nil)
		if rrClient.Code != http.StatusCreated {
			t.Fatalf("create oauth client: %d %s", rrClient.Code, rrClient.Body.String())
		}
		var clientResp struct {
			ID       string `json:"id"`
			ClientID string `json:"client_id"`
		}
		_ = json.Unmarshal(rrClient.Body.Bytes(), &clientResp)

		rrCORSOK := doJSONReq(t, h, http.MethodOptions, "/api/v1/data-products/"+dpID.String()+"/records", "", spaOrigin, nil, nil)
		if rrCORSOK.Code != http.StatusNoContent || rrCORSOK.Header().Get("Access-Control-Allow-Origin") != spaOrigin {
			t.Fatalf("expected 204 CORS for allowed origin, got %d ACAO=%q", rrCORSOK.Code, rrCORSOK.Header().Get("Access-Control-Allow-Origin"))
		}
		rrCORSBad := doJSONReq(t, h, http.MethodOptions, "/api/v1/data-products/"+dpID.String()+"/records", "", "https://evil.test", nil, nil)
		if rrCORSBad.Code != http.StatusForbidden || rrCORSBad.Header().Get("Access-Control-Allow-Origin") != "" {
			t.Fatalf("expected 403 CORS for evil origin, got %d ACAO=%q", rrCORSBad.Code, rrCORSBad.Header().Get("Access-Control-Allow-Origin"))
		}

		codeVerifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk-extra-entropy-123456"
		sum := sha256.Sum256([]byte(codeVerifier))
		codeChallenge := base64.RawURLEncoding.EncodeToString(sum[:])

		rrBadRedir := doJSONReq(t, h, http.MethodPost, "/api/v1/oauth/authorize", euJWT, "", map[string]any{
			"client_id":             clientResp.ClientID,
			"redirect_uri":          redirectURI + "/evil",
			"response_type":         "code",
			"scope":                 "dp:read mcp",
			"state":                 "st1",
			"code_challenge":        codeChallenge,
			"code_challenge_method": "S256",
		}, nil)
		if rrBadRedir.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on invalid redirect_uri, got %d", rrBadRedir.Code)
		}

		rrAuth := doJSONReq(t, h, http.MethodPost, "/api/v1/oauth/authorize", euJWT, "", map[string]any{
			"client_id":             clientResp.ClientID,
			"redirect_uri":          redirectURI,
			"response_type":         "code",
			"scope":                 "dp:read glossary:read mcp",
			"state":                 "spa-state-42",
			"code_challenge":        codeChallenge,
			"code_challenge_method": "S256",
		}, nil)
		if rrAuth.Code != http.StatusFound {
			t.Fatalf("expected 302 authorize, got %d %s", rrAuth.Code, rrAuth.Body.String())
		}
		loc, err := url.Parse(rrAuth.Header().Get("Location"))
		if err != nil {
			t.Fatalf("parse Location: %v", err)
		}
		authCode := loc.Query().Get("code")
		if authCode == "" || loc.Query().Get("state") != "spa-state-42" {
			t.Fatalf("unexpected redirect location: %s", loc.String())
		}

		rrWrongVer := doJSONReq(t, h, http.MethodPost, "/api/v1/oauth/token", "", spaOrigin, map[string]any{
			"grant_type":    "authorization_code",
			"code":          authCode,
			"redirect_uri":  redirectURI,
			"client_id":     clientResp.ClientID,
			"code_verifier": "wrong-verifier-value-that-does-not-match-challenge",
		}, nil)
		if rrWrongVer.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on wrong code_verifier, got %d", rrWrongVer.Code)
		}

		rrTok := doJSONReq(t, h, http.MethodPost, "/api/v1/oauth/token", "", spaOrigin, map[string]any{
			"grant_type":    "authorization_code",
			"code":          authCode,
			"redirect_uri":  redirectURI,
			"client_id":     clientResp.ClientID,
			"code_verifier": codeVerifier,
		}, nil)
		if rrTok.Code != http.StatusOK {
			t.Fatalf("token exchange failed: %d %s", rrTok.Code, rrTok.Body.String())
		}
		var tokResp struct {
			AccessToken  string `json:"access_token"`
			RefreshToken string `json:"refresh_token"`
			Scope        string `json:"scope"`
		}
		_ = json.Unmarshal(rrTok.Body.Bytes(), &tokResp)
		if tokResp.AccessToken == "" || tokResp.RefreshToken == "" {
			t.Fatalf("missing tokens: %s", rrTok.Body.String())
		}

		rrList := doJSONReq(t, h, http.MethodGet, "/api/v1/data-products/"+dpID.String()+"/records", tokResp.AccessToken, spaOrigin, nil, nil)
		if rrList.Code != http.StatusOK || rrList.Header().Get("Access-Control-Allow-Origin") != spaOrigin {
			t.Fatalf("cross-origin GET records failed: %d %s", rrList.Code, rrList.Body.String())
		}
		if strings.Contains(rrList.Body.String(), "bob@acme.com") || strings.Contains(rrList.Body.String(), "ana@acme.com") {
			t.Fatalf("RLS or PII leak in SPA response: %s", rrList.Body.String())
		}

		rrWriteNarrow := doJSONReq(t, h, http.MethodPost, "/api/v1/data-products/"+dpID.String()+"/records", tokResp.AccessToken, spaOrigin, map[string]any{
			"external_key": "es-oauth-blocked", "values": map[string]any{"region": "ES"},
		}, nil)
		if rrWriteNarrow.Code != http.StatusForbidden {
			t.Fatalf("expected 403 scope narrowing on write, got %d %s", rrWriteNarrow.Code, rrWriteNarrow.Body.String())
		}

		rrMCPBadOrigin := doJSONReq(t, h, http.MethodPost, "/api/v1/mcp", tokResp.AccessToken, "https://evil.test", map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "initialize",
		}, nil)
		if rrMCPBadOrigin.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for bad MCP Origin, got %d", rrMCPBadOrigin.Code)
		}

		rrMCPInit := doJSONReq(t, h, http.MethodPost, "/api/v1/mcp", tokResp.AccessToken, spaOrigin, map[string]any{
			"jsonrpc": "2.0", "id": 1, "method": "initialize",
		}, nil)
		if rrMCPInit.Code != http.StatusOK || !strings.Contains(rrMCPInit.Body.String(), "2025-03-26") {
			t.Fatalf("MCP initialize failed: %d %s", rrMCPInit.Code, rrMCPInit.Body.String())
		}

		rrMCPTools := doJSONReq(t, h, http.MethodPost, "/api/v1/mcp", tokResp.AccessToken, spaOrigin, map[string]any{
			"jsonrpc": "2.0", "id": 2, "method": "tools/list",
		}, nil)
		if rrMCPTools.Code != http.StatusOK || !strings.Contains(rrMCPTools.Body.String(), "list_records") || strings.Contains(rrMCPTools.Body.String(), "upsert_record") {
			t.Fatalf("MCP tools/list should show read tools and hide write tools: %d %s", rrMCPTools.Code, rrMCPTools.Body.String())
		}

		rrMCPList := doJSONReq(t, h, http.MethodPost, "/api/v1/mcp", tokResp.AccessToken, spaOrigin, map[string]any{
			"jsonrpc": "2.0", "id": 3, "method": "tools/call",
			"params": map[string]any{"name": "list_records", "arguments": map[string]any{"data_product_id": dpID.String()}},
		}, nil)
		if rrMCPList.Code != http.StatusOK || strings.Contains(rrMCPList.Body.String(), "ana@acme.com") || strings.Contains(rrMCPList.Body.String(), "us-1") {
			t.Fatalf("MCP list_records leak or failure: %d %s", rrMCPList.Code, rrMCPList.Body.String())
		}

		rrMCPWriteRO := doJSONReq(t, h, http.MethodPost, "/api/v1/mcp", tokResp.AccessToken, spaOrigin, map[string]any{
			"jsonrpc": "2.0", "id": 4, "method": "tools/call",
			"params": map[string]any{"name": "upsert_record", "arguments": map[string]any{"data_product_id": dpID.String(), "values": map[string]any{"region": "ES"}}},
		}, nil)
		if rrMCPWriteRO.Code != http.StatusOK || !strings.Contains(rrMCPWriteRO.Body.String(), `"isError":true`) {
			t.Fatalf("expected MCP write rejected for read-only token: %d %s", rrMCPWriteRO.Code, rrMCPWriteRO.Body.String())
		}

		rrMCPWritePII := doJSONReq(t, h, http.MethodPost, "/api/v1/mcp", euJWT, "", map[string]any{
			"jsonrpc": "2.0", "id": 5, "method": "tools/call",
			"params": map[string]any{"name": "upsert_record", "arguments": map[string]any{"data_product_id": dpID.String(), "external_key": "es-1", "values": map[string]any{"email": "hack@acme.com"}}},
		}, nil)
		if rrMCPWritePII.Code != http.StatusOK || !strings.Contains(rrMCPWritePII.Body.String(), "masked_column_write_forbidden") {
			t.Fatalf("expected MCP masked_column_write_forbidden: %d %s", rrMCPWritePII.Code, rrMCPWritePII.Body.String())
		}

		rrMCPRes := doJSONReq(t, h, http.MethodPost, "/api/v1/mcp", tokResp.AccessToken, spaOrigin, map[string]any{
			"jsonrpc": "2.0", "id": 6, "method": "resources/read",
			"params": map[string]any{"uri": "gratia://data-products/" + dpID.String() + "/schema"},
		}, nil)
		if rrMCPRes.Code != http.StatusOK || !strings.Contains(rrMCPRes.Body.String(), "region") {
			t.Fatalf("MCP resources/read failed: %d %s", rrMCPRes.Code, rrMCPRes.Body.String())
		}

		rrRef1 := doJSONReq(t, h, http.MethodPost, "/api/v1/oauth/token", "", spaOrigin, map[string]any{
			"grant_type":    "refresh_token",
			"refresh_token": tokResp.RefreshToken,
			"client_id":     clientResp.ClientID,
		}, nil)
		if rrRef1.Code != http.StatusOK {
			t.Fatalf("refresh rotation failed: %d %s", rrRef1.Code, rrRef1.Body.String())
		}
		var ref1Resp struct {
			RefreshToken string `json:"refresh_token"`
		}
		_ = json.Unmarshal(rrRef1.Body.Bytes(), &ref1Resp)

		rrReuse := doJSONReq(t, h, http.MethodPost, "/api/v1/oauth/token", "", spaOrigin, map[string]any{
			"grant_type":    "refresh_token",
			"refresh_token": tokResp.RefreshToken,
			"client_id":     clientResp.ClientID,
		}, nil)
		if rrReuse.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 on refresh token reuse, got %d", rrReuse.Code)
		}
		rrRef2 := doJSONReq(t, h, http.MethodPost, "/api/v1/oauth/token", "", spaOrigin, map[string]any{
			"grant_type":    "refresh_token",
			"refresh_token": ref1Resp.RefreshToken,
			"client_id":     clientResp.ClientID,
		}, nil)
		if rrRef2.Code != http.StatusBadRequest {
			t.Fatalf("expected 400 after family revocation, got %d %s", rrRef2.Code, rrRef2.Body.String())
		}

		if err := auth.BumpUserTokenVersion(ctx, euUserID); err != nil {
			t.Fatal(err)
		}
		rrRevokedJWT := doJSONReq(t, h, http.MethodGet, "/api/v1/auth/me", tokResp.AccessToken, spaOrigin, nil, nil)
		if rrRevokedJWT.Code != http.StatusUnauthorized {
			t.Fatalf("expected 401 after token_version bump, got %d %s", rrRevokedJWT.Code, rrRevokedJWT.Body.String())
		}

		rrRev := doJSONReq(t, h, http.MethodPost, "/api/v1/oauth/revoke", "", spaOrigin, map[string]any{"token": ref1Resp.RefreshToken}, nil)
		if rrRev.Code != http.StatusOK {
			t.Fatalf("expected 200 on revoke, got %d", rrRev.Code)
		}
	})
}
