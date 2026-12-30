package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/rbac"
	"gratia/internal/resourceacl"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestRBACV2_HTTP_EndToEnd(t *testing.T) {
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, url)
	if err != nil || pool.Ping(ctx) != nil {
		t.Skip("postgres unavailable")
	}
	defer pool.Close()

	prevPool := db.Pool
	db.Pool = pool
	rbac.ResetShared()
	t.Cleanup(func() { rbac.ResetShared(); db.Pool = prevPool })
	resourceacl.InvalidateAllResourceACL()

	var adminID uuid.UUID
	if err := pool.QueryRow(ctx, "SELECT id FROM gratia.users ORDER BY created_at ASC LIMIT 1").Scan(&adminID); err != nil {
		t.Skip("no seed admin user in DB")
	}

	suffix := uuid.NewString()[:8]
	createUser := func(tag string) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx,
			"INSERT INTO gratia.users (email, name, password_hash, enabled) VALUES ($1, $2, 'x', true) RETURNING id",
			"v2_"+tag+"_"+suffix+"@test.local", "V2 "+tag,
		).Scan(&id); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id = $1", id) })
		return id
	}
	createGroup := func(name string, member uuid.UUID) uuid.UUID {
		var gid uuid.UUID
		if err := pool.QueryRow(ctx, "INSERT INTO gratia.user_groups (name) VALUES ($1) RETURNING id", name+"_"+suffix).Scan(&gid); err != nil {
			t.Fatalf("insert group: %v", err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.user_groups WHERE id = $1", gid) })
		if member != uuid.Nil {
			if _, err := pool.Exec(ctx, "INSERT INTO gratia.user_group_members (group_id, user_id) VALUES ($1, $2)", gid, member); err != nil {
				t.Fatalf("insert member: %v", err)
			}
		}
		return gid
	}

	uSponsor := createUser("sponsor")
	uES := createUser("es")
	uUnmask := createUser("unmask")
	uOutsider := createUser("outsider")
	gES := createGroup("iberia", uES)
	gAudit := createGroup("audit", uUnmask)
	// Also add uUnmask to gES so they see ES rows unmasked
	_, _ = pool.Exec(ctx, "INSERT INTO gratia.user_group_members (group_id, user_id) VALUES ($1, $2)", gES, uUnmask)

	var knID, dpID, agentID uuid.UUID
	if err := pool.QueryRow(ctx,
		"INSERT INTO gratia.knowledge (name, slug, description, owner_user_id) VALUES ($1, $2, 'v2', $3) RETURNING id",
		"v2_kn_"+suffix, "v2-kn-"+suffix, uSponsor,
	).Scan(&knID); err != nil {
		t.Fatalf("insert knowledge: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.knowledge WHERE id = $1", knID) })

	schema := dataproducts.AttributeSchema{
		Version: 1,
		Fields: []dataproducts.AttributeField{
			{Name: "region", Type: "text"},
			{Name: "email", Type: "text"},
			{Name: "amount", Type: "numeric"},
		},
	}
	schemaBytes, _ := json.Marshal(schema)
	rel := "dp_v2_http_" + suffix
	if err := dataproducts.CreateRecordsTable(ctx, pool, rel, schema); err != nil {
		t.Fatalf("create records table: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), fmt.Sprintf("DROP TABLE IF EXISTS gratia_records.%q", rel)) })

	if err := pool.QueryRow(ctx,
		"INSERT INTO gratia.data_products (knowledge_id, name, display_name, status, owner_user_id, records_relation, attribute_schema) VALUES ($1, $2, 'DP V2', 'production', $3, $4, $5) RETURNING id",
		knID, "v2_dp_"+suffix, uSponsor, "gratia_records."+rel, schemaBytes,
	).Scan(&dpID); err != nil {
		t.Fatalf("insert dp: %v", err)
	}
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.data_products WHERE id = $1", dpID) })

	// Seed 2 records
	unscoped := dataproducts.RecordStore{Pool: pool, Relation: rel, Schema: schema}
	_, _ = unscoped.UpsertRecord(ctx, "k-es", map[string]any{"region": "ES", "email": "alice@iberia.es", "amount": 100}, "ingest", nil, nil)
	_, _ = unscoped.UpsertRecord(ctx, "k-us", map[string]any{"region": "US", "email": "bob@us.com", "amount": 500}, "ingest", nil, nil)

	// Create 2 knowledge documents
	var docOpenID, docSecretID uuid.UUID
	_ = pool.QueryRow(ctx, "INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status, extracted_text) VALUES ($1, 'public.txt', 'ready', 'hello public') RETURNING id", knID).Scan(&docOpenID)
	_ = pool.QueryRow(ctx, "INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status, extracted_text) VALUES ($1, 'secret.txt', 'ready', 'hello secret') RETURNING id", knID).Scan(&docSecretID)

	// Create agent bound to knID and dpID
	_ = pool.QueryRow(ctx,
		"INSERT INTO gratia.agents (name, indicator, sponsor_id, knowledge_ids, data_product_ids, enabled) VALUES ($1, $2, $3, $4, $5, true) RETURNING id",
		"v2_agent_"+suffix, "v2-agent-"+suffix, uSponsor, []uuid.UUID{knID}, []uuid.UUID{dpID},
	).Scan(&agentID)
	t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.agents WHERE id = $1", agentID) })

	// Router
	r := chi.NewRouter()
	r.Get("/api/v1/data-products/{id}/row-rules", GetDataProductRowRules)
	r.Put("/api/v1/data-products/{id}/row-rules", PutDataProductRowRules)
	r.Get("/api/v1/data-products/{id}/pii", GetDataProductPII)
	r.Put("/api/v1/data-products/{id}/pii", PutDataProductPII)
	r.Get("/api/v1/data-products/{id}/records", ListDataProductRecords)
	r.Post("/api/v1/data-products/{id}/records", UpsertDataProductRecord)
	r.Delete("/api/v1/data-products/{id}/records/{rid}", DeleteDataProductRecord)
	r.Get("/api/v1/knowledge/{id}/documents", ListKnowledgeDocuments)
	r.Get("/api/v1/knowledge/{id}/documents/{docId}/preview", PreviewKnowledgeDocument)
	r.Put("/api/v1/knowledge/{id}/documents/{docId}/acl", PutKnowledgeDocumentACL)
	r.Get("/api/v1/agents/{id}/effective-access", GetAgentEffectiveAccess)

	doReq := func(method, path string, asUser uuid.UUID, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		if asUser != uuid.Nil {
			req = req.WithContext(auth.ContextWithUserID(req.Context(), asUser))
		}
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}

	// 1. PUT row-rules: group gES -> region = ES
	rec := doReq("PUT", "/api/v1/data-products/"+dpID.String()+"/row-rules", adminID, map[string]any{
		"rules": []map[string]any{
			{"subject_type": "group", "subject_id": gES.String(), "column_name": "region", "operator": "eq", "value": "ES"},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT row-rules: %d %s", rec.Code, rec.Body.String())
	}

	// 2. PUT PII: email = mask, unmask_groups = [gAudit]
	rec = doReq("PUT", "/api/v1/data-products/"+dpID.String()+"/pii", adminID, map[string]any{
		"entries": []map[string]any{
			{"column_name": "email", "pii_type": "email", "handling": "mask", "unmask_groups": []string{gAudit.String()}},
		},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT pii: %d %s", rec.Code, rec.Body.String())
	}

	for _, uid := range []uuid.UUID{uES, uUnmask} {
		_, _ = pool.Exec(ctx, "INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) VALUES ('data_product', $1, 'user', $2, 'write') ON CONFLICT DO NOTHING", dpID, uid)
		_, _ = pool.Exec(ctx, "INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) VALUES ('knowledge', $1, 'user', $2, 'read') ON CONFLICT DO NOTHING", knID, uid)
	}
	resourceacl.InvalidateResourceACL(resourceacl.TypeDataProduct, dpID)
	resourceacl.InvalidateResourceACL(resourceacl.TypeKnowledge, knID)

	// 3. GET records as uES -> 1 row (ES), email masked
	rec = doReq("GET", "/api/v1/data-products/"+dpID.String()+"/records", uES, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET records uES: %d %s", rec.Code, rec.Body.String())
	}
	var listResp struct {
		Items []map[string]any `json:"items"`
		Count int              `json:"count"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if listResp.Count != 1 || listResp.Items[0]["email"] != "a***@iberia.es" {
		t.Fatalf("uES records unexpected: %+v", listResp)
	}

	// 4. GET records as uES filtering by masked email -> 400 Bad Request
	rec = doReq("GET", "/api/v1/data-products/"+dpID.String()+"/records?email=alice@iberia.es", uES, nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 filtering by masked col, got %d %s", rec.Code, rec.Body.String())
	}

	// 5. GET records as uUnmask -> 1 row (ES), email UNMASKED
	rec = doReq("GET", "/api/v1/data-products/"+dpID.String()+"/records", uUnmask, nil)
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if listResp.Count != 1 || listResp.Items[0]["email"] != "alice@iberia.es" {
		t.Fatalf("uUnmask should see unmasked ES row: %+v", listResp)
	}

	// 6. POST record out-of-scope as uES -> 403 Forbidden
	rec = doReq("POST", "/api/v1/data-products/"+dpID.String()+"/records", uES, map[string]any{
		"external_key": "k-bad", "values": map[string]any{"region": "US", "email": "x@y.com", "amount": 1},
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 out-of-scope upsert, got %d %s", rec.Code, rec.Body.String())
	}

	// 7. DELETE hidden row k-us as uES -> 404
	rec = doReq("DELETE", "/api/v1/data-products/"+dpID.String()+"/records/k-us", uES, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 deleting hidden row, got %d", rec.Code)
	}

	// 8. Knowledge document ACL: restrict docSecretID to gAudit
	rec = doReq("PUT", "/api/v1/knowledge/"+knID.String()+"/documents/"+docSecretID.String()+"/acl", adminID, map[string]any{
		"allowed_groups": []string{gAudit.String()},
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT doc acl: %d %s", rec.Code, rec.Body.String())
	}

	// uES lists docs -> sees only public.txt (1 doc); preview secret.txt -> 404
	rec = doReq("GET", "/api/v1/knowledge/"+knID.String()+"/documents", uES, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET docs uES: %d %s", rec.Code, rec.Body.String())
	}
	var docs []map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &docs)
	if len(docs) != 1 || docs[0]["fileName"] != "public.txt" {
		t.Fatalf("uES should see only public.txt, got %+v", docs)
	}
	rec = doReq("GET", "/api/v1/knowledge/"+knID.String()+"/documents/"+docSecretID.String()+"/preview", uES, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 previewing restricted doc, got %d", rec.Code)
	}

	// Collection-level ACL fix: restrict knID to gES -> uOutsider gets 404 on ListKnowledgeDocuments
	_, _ = pool.Exec(ctx, "INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id) VALUES ('knowledge', $1, 'group', $2)", knID, gES)
	resourceacl.InvalidateResourceACL(resourceacl.TypeKnowledge, knID)
	rec = doReq("GET", "/api/v1/knowledge/"+knID.String()+"/documents", uOutsider, nil)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for outsider on restricted collection documents, got %d", rec.Code)
	}

	// 9. Effective access preview for uES: shows row_rules (1), masked_columns (email:mask), restricted_documents (1)
	rec = doReq("GET", "/api/v1/agents/"+agentID.String()+"/effective-access?user_id="+uES.String(), adminID, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET effective-access: %d %s", rec.Code, rec.Body.String())
	}
	var eff struct {
		Knowledge    []effectiveAccessKnowledge    `json:"knowledge"`
		DataProducts []effectiveAccessDataProduct  `json:"data_products"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &eff)
	if len(eff.Knowledge) != 1 || eff.Knowledge[0].RestrictedDocuments != 1 {
		t.Fatalf("expected restricted_documents=1 for uES, got %+v", eff.Knowledge)
	}
	if len(eff.DataProducts) != 1 || len(eff.DataProducts[0].RowRules) != 1 || eff.DataProducts[0].MaskedColumns["email"] != "mask" {
		t.Fatalf("expected 1 row_rule + masked email for uES, got %+v", eff.DataProducts)
	}
}
