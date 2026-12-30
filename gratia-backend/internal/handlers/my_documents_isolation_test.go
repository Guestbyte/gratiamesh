package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/rbac"
	"gratia/internal/resourceacl"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Mis Documentos of one user must not be listable, searchable, downloadable or
// previewable by other non-admin users, even when the personal collection has no ACL rows.
func TestMyDocumentsIsolation_OtherUsersDenied(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	pool := db.Pool
	rbac.ResetShared()
	t.Cleanup(rbac.ResetShared)
	resourceacl.InvalidateAllResourceACL()

	suffix := uuid.NewString()[:8]
	mkUser := func(tag, role string) uuid.UUID {
		var id uuid.UUID
		if err := pool.QueryRow(ctx, "INSERT INTO gratia.users (email, name, password_hash, enabled) VALUES ($1, $2, 'x', true) RETURNING id",
			"iso_"+tag+"_"+suffix+"@test.local", "Iso "+tag).Scan(&id); err != nil {
			t.Fatalf("insert user: %v", err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.users WHERE id = $1", id) })
		if _, err := pool.Exec(ctx, "INSERT INTO gratia.user_roles (user_id, role_id) SELECT $1, id FROM gratia.roles WHERE name = $2 ON CONFLICT DO NOTHING", id, role); err != nil {
			t.Fatalf("assign role %s: %v", role, err)
		}
		return id
	}
	owner := mkUser("owner", "operator")
	admin := mkUser("admin", "admin")

	mkPersonal := func(name string, aclUsers ...uuid.UUID) (uuid.UUID, uuid.UUID) {
		var kid uuid.UUID
		if err := pool.QueryRow(ctx, "INSERT INTO gratia.knowledge (name, slug, source_type, owner_user_id) VALUES ($1, $2, 'files', $3) RETURNING id",
			name+" "+suffix, strings.ToLower(strings.ReplaceAll(name, " ", "-"))+"-"+suffix, owner).Scan(&kid); err != nil {
			t.Fatalf("insert personal knowledge: %v", err)
		}
		t.Cleanup(func() { _, _ = pool.Exec(context.Background(), "DELETE FROM gratia.knowledge WHERE id = $1", kid) })
		var did uuid.UUID
		if err := pool.QueryRow(ctx, "INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status, extracted_text) VALUES ($1, 'finiquito.txt', 'ready', 'contenido privado del finiquito') RETURNING id", kid).Scan(&did); err != nil {
			t.Fatalf("insert document: %v", err)
		}
		if _, err := pool.Exec(ctx, "INSERT INTO gratia.knowledge_personal (knowledge_id) VALUES ($1)", kid); err != nil {
			t.Fatalf("mark personal: %v", err)
		}
		for _, u := range aclUsers {
			if _, err := pool.Exec(ctx, "INSERT INTO gratia.resource_acl (resource_type, resource_id, subject_type, subject_id, access_level) VALUES ('knowledge', $1, 'user', $2, 'read')", kid, u); err != nil {
				t.Fatalf("insert acl: %v", err)
			}
		}
		return kid, did
	}
	personal, doc := mkPersonal("Mis Documentos iso")
	// Prod shape: collection Personal with explicit ACL (root + owner).
	personalACL, docACL := mkPersonal("Personal iso", admin, owner)

	r := chi.NewRouter()
	r.Use(GuardResourcePath)
	r.Get("/api/v1/knowledge", ListKnowledge)
	r.Get("/api/v1/knowledge/{id}", GetKnowledge)
	r.Get("/api/v1/knowledge/{id}/documents", ListKnowledgeDocuments)
	r.Get("/api/v1/knowledge/{id}/documents/{docId}/file", DownloadKnowledgeDocument)
	r.Get("/api/v1/knowledge/{id}/documents/{docId}/preview", PreviewKnowledgeDocument)
	r.Post("/api/v1/knowledge/{id}/search", SearchKnowledge)

	do := func(method, path string, as uuid.UUID, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(auth.ContextWithUserID(req.Context(), as))
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, req)
		return rec
	}
	listed := func(as, kid uuid.UUID) bool {
		rec := do(http.MethodGet, "/api/v1/knowledge", as, "")
		var items []map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &items)
		for _, it := range items {
			if it["id"] == kid.String() {
				return true
			}
		}
		return false
	}

	for _, role := range []string{"developer", "analyst", "readonly"} {
		other := mkUser(role, role)
		for _, tc := range []struct {
			name string
			kid  uuid.UUID
			did  uuid.UUID
		}{{"no-acl", personal, doc}, {"explicit-acl", personalACL, docACL}} {
			base := "/api/v1/knowledge/" + tc.kid.String()
			if listed(other, tc.kid) {
				t.Errorf("%s/%s: other user sees personal collection in GET /api/v1/knowledge", role, tc.name)
			}
			for _, ep := range []struct{ method, path, body string }{
				{http.MethodGet, base, ""},
				{http.MethodGet, base + "/documents", ""},
				{http.MethodGet, base + "/documents/" + tc.did.String() + "/file", ""},
				{http.MethodGet, base + "/documents/" + tc.did.String() + "/preview", ""},
				{http.MethodPost, base + "/search", `{"query":"finiquito"}`},
			} {
				if rec := do(ep.method, ep.path, other, ep.body); rec.Code != http.StatusForbidden {
					t.Errorf("%s/%s: %s %s = %d, want 403", role, tc.name, ep.method, ep.path, rec.Code)
				}
			}
		}
	}

	// Owner and admin keep access.
	for _, as := range []struct {
		name string
		id   uuid.UUID
	}{{"owner", owner}, {"admin", admin}} {
		for _, kid := range []uuid.UUID{personal, personalACL} {
			if !listed(as.id, kid) {
				t.Errorf("%s: personal collection %s missing from list", as.name, kid)
			}
			base := "/api/v1/knowledge/" + kid.String()
			if rec := do(http.MethodGet, base+"/documents", as.id, ""); rec.Code != http.StatusOK {
				t.Errorf("%s: documents = %d, want 200", as.name, rec.Code)
			}
		}
		did := doc
		if rec := do(http.MethodGet, "/api/v1/knowledge/"+personal.String()+"/documents/"+did.String()+"/preview", as.id, ""); rec.Code != http.StatusOK {
			t.Errorf("%s: preview = %d, want 200", as.name, rec.Code)
		}
	}
}
