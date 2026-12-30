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

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func TestUserDataExport_SelfServiceAndAdminMyDocsIsolation(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	queries := db.New(db.Pool)

	hash, _ := auth.HashPassword("export-test-pw")
	owner, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email: "gdpr-owner-" + uuid.New().String()[:8] + "@example.com", Name: "Owner", PasswordHash: hash, Role: "user",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = queries.DeleteUser(context.Background(), owner.ID) })

	admin, err := queries.CreateUser(ctx, db.CreateUserParams{
		Email: "gdpr-admin-" + uuid.New().String()[:8] + "@example.com", Name: "Admin", PasswordHash: hash, Role: "admin",
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = queries.DeleteUser(context.Background(), admin.ID) })

	var colID uuid.UUID
	suffix := uuid.New().String()[:8]
	if err := db.Pool.QueryRow(ctx,
		"INSERT INTO gratia.knowledge (name, slug, source_type, owner_user_id) VALUES ($1, $2, 'files', $3) RETURNING id",
		"Mis Docs "+suffix, "mis-docs-"+suffix, owner.ID,
	).Scan(&colID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.Pool.Exec(context.Background(), "DELETE FROM gratia.knowledge WHERE id = $1", colID) })

	if _, err := db.Pool.Exec(ctx, "INSERT INTO gratia.knowledge_personal (knowledge_id) VALUES ($1)", colID); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Pool.Exec(ctx,
		"INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, storage_key, content_type, file_size, status) VALUES ($1, $2, $3, 'application/pdf', 1024, 'ready')",
		colID, "private-tax-return.pdf", "userdocs/"+owner.ID.String()+"/private-tax-return.pdf",
	); err != nil {
		t.Fatal(err)
	}

	// 1. Self-service JSON export MUST include owner's My Documents metadata
	reqSelf := httptest.NewRequest(http.MethodGet, "/api/v1/users/me/data-export?format=json", nil)
	reqSelf = reqSelf.WithContext(auth.ContextWithUserID(reqSelf.Context(), owner.ID))
	recSelf := httptest.NewRecorder()
	ExportMyData(recSelf, reqSelf)
	if recSelf.Code != http.StatusOK {
		t.Fatalf("self export status=%d body=%s", recSelf.Code, recSelf.Body.String())
	}
	var selfPayload userDataExportPayload
	if err := json.Unmarshal(recSelf.Body.Bytes(), &selfPayload); err != nil {
		t.Fatal(err)
	}
	if len(selfPayload.MyDocuments) != 1 || selfPayload.MyDocuments[0].Filename != "private-tax-return.pdf" {
		t.Fatalf("expected owner self-export to include private-tax-return.pdf, got %+v", selfPayload.MyDocuments)
	}
	if selfPayload.AIGeneratedNotice == "" {
		t.Fatal("expected AI generated notice in export")
	}

	// 2. Self-service CSV export works
	reqCSV := httptest.NewRequest(http.MethodGet, "/api/v1/users/me/data-export?format=csv", nil)
	reqCSV = reqCSV.WithContext(auth.ContextWithUserID(reqCSV.Context(), owner.ID))
	recCSV := httptest.NewRecorder()
	ExportMyData(recCSV, reqCSV)
	if recCSV.Code != http.StatusOK || !strings.Contains(recCSV.Body.String(), "private-tax-return.pdf") {
		t.Fatalf("expected CSV with owner doc, status=%d body=%s", recCSV.Code, recCSV.Body.String())
	}

	// 3. Admin export for another user MUST exclude Mis Documentos completely
	r := chi.NewRouter()
	r.Get("/api/v1/users/{id}/data-export", ExportUserData)
	reqAdmin := httptest.NewRequest(http.MethodGet, "/api/v1/users/"+owner.ID.String()+"/data-export?format=json", nil)
	reqAdmin = reqAdmin.WithContext(auth.ContextWithUserID(reqAdmin.Context(), admin.ID))
	recAdmin := httptest.NewRecorder()
	r.ServeHTTP(recAdmin, reqAdmin)
	if recAdmin.Code != http.StatusOK {
		t.Fatalf("admin export status=%d body=%s", recAdmin.Code, recAdmin.Body.String())
	}
	if strings.Contains(recAdmin.Body.String(), "private-tax-return.pdf") {
		t.Fatalf("admin export MUST NOT expose another user's Mis Documentos: %s", recAdmin.Body.String())
	}
	var adminPayload userDataExportPayload
	if err := json.Unmarshal(recAdmin.Body.Bytes(), &adminPayload); err != nil {
		t.Fatal(err)
	}
	if !adminPayload.MyDocumentsExcluded || len(adminPayload.MyDocuments) != 0 {
		t.Fatalf("expected MyDocumentsExcluded=true and empty MyDocuments, got %+v", adminPayload)
	}
}
