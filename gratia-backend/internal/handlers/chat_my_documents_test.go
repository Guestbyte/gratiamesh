package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// createTestUser inserts a real user row (owner FK constraint) and returns its id.
func createTestUser(t *testing.T, queries *db.Queries, tag string) uuid.UUID {
	t.Helper()
	u, err := queries.CreateUser(context.Background(), db.CreateUserParams{
		Email:        "my-docs-" + tag + "-" + uuid.NewString()[:12] + "@example.test",
		Name:         "MyDocs " + tag,
		PasswordHash: "$argon2id$v=19$m=65536,t=1,p=4$test",
		Role:         "user",
	})
	if err != nil {
		t.Fatalf("create test user: %v", err)
	}
	t.Cleanup(func() {
		if qerr := queries.DeleteUser(context.Background(), u.ID); qerr != nil {
			t.Logf("cleanup user: %v", qerr)
		}
	})
	return u.ID
}

// createOwnerDoc inserts a personal knowledge collection for owner.
func createOwnerDoc(t *testing.T, queries *db.Queries, owner uuid.UUID) db.GratiaKnowledge {
	t.Helper()
	k, err := queries.CreateKnowledgeForOwner(context.Background(), db.CreateKnowledgeForOwnerParams{
		Name:        "doc-" + uuid.NewString()[:8],
		Slug:        "d" + uuid.NewString()[:12],
		Description: pgtype.Text{},
		ContentType: pgtype.Text{String: "text/plain", Valid: true},
		FileName:    pgtype.Text{String: "notes.txt", Valid: true},
		FileSize:    pgtype.Int8{Int64: 42, Valid: true},
		SourceType:  "files",
		S3Prefix:    pgtype.Text{},
		S3Bucket:    pgtype.Text{},
		OwnerUserID: uuid.NullUUID{UUID: owner, Valid: true},
	})
	if err != nil {
		t.Fatalf("create owner doc: %v", err)
	}
	t.Cleanup(func() {
		_, _ = queries.DeleteKnowledge(context.Background(), k.ID)
	})
	return k
}

// myDocsRequest builds an authenticated request for the given handler.
// id is the document id injected as the chi URL param "id".
func myDocsRequest(t *testing.T, method, path, userID, docID string) *http.Request {
	t.Helper()
	req := httptest.NewRequest(method, path, nil)
	id, err := uuid.Parse(userID)
	if err != nil {
		t.Fatalf("bad userID %s: %v", userID, err)
	}
	req = req.WithContext(auth.ContextWithUserID(req.Context(), id))
	rctx := chi.NewRouteContext()
	rctx.URLParams.Add("id", docID)
	req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, rctx))
	return req
}

func TestMyDocumentsOwnership_UserCannotSeeOthers(t *testing.T) {
	initDB(t)
	queries := db.New(db.Pool)

	ownerA := createTestUser(t, queries, "a")
	ownerB := createTestUser(t, queries, "b")
	doc := createOwnerDoc(t, queries, ownerA)

	// B lists: empty.
	w := httptest.NewRecorder()
	ListMyKnowledge(w, myDocsRequest(t, http.MethodGet, "/api/v1/chat/my-documents", ownerB.String(), ""))
	if w.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", w.Code, w.Body.String())
	}
	body := w.Body.String()
	for _, forbidden := range []string{doc.ID.String(), doc.Name} {
		if contains(body, forbidden) {
			t.Fatalf("user B saw A's document: %s", body)
		}
	}

	// B tries to download A's doc: 404 (ownership check).
	w2 := httptest.NewRecorder()
	GetMyKnowledgeFile(w2, myDocsRequest(t, http.MethodGet, "/api/v1/chat/my-documents/"+doc.ID.String()+"/file", ownerB.String(), doc.ID.String()))
	if w2.Code != http.StatusNotFound {
		t.Fatalf("download other's doc status=%d want 404", w2.Code)
	}

	// B tries to delete A's doc: 404 (ownership check).
	w3 := httptest.NewRecorder()
	DeleteMyKnowledge(w3, myDocsRequest(t, http.MethodDelete, "/api/v1/chat/my-documents/"+doc.ID.String(), ownerB.String(), doc.ID.String()))
	if w3.Code != http.StatusNotFound {
		t.Fatalf("delete other's doc status=%d want 404", w3.Code)
	}

	// A still owns it.
	k, err := queries.GetKnowledgeByOwner(context.Background(), db.GetKnowledgeByOwnerParams{
		ID:          doc.ID,
		OwnerUserID: uuid.NullUUID{UUID: ownerA, Valid: true},
	})
	if err != nil {
		t.Fatalf("A lost ownership: %v", err)
	}
	if k.ID != doc.ID {
		t.Fatalf("unexpected doc: %v", k.ID)
	}
}

func contains(s, sub string) bool {
	return len(sub) > 0 && indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
