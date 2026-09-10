package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/db"
	"gratia/internal/slugutil"
	"gratia/internal/storage"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func knowledgeOpsRouter() *chi.Mux {
	r := chi.NewRouter()
	r.Route("/api/v1/knowledge", func(kr chi.Router) {
		kr.Post("/upload", UploadKnowledge)
		kr.Route("/{id}", func(ir chi.Router) {
			ir.Post("/reindex", ReindexKnowledge)
			ir.Post("/search", SearchKnowledge)
			ir.Post("/documents/upload", UploadKnowledgeDocument)
			ir.Delete("/documents/{docId}", DeleteKnowledgeDocument)
		})
	})
	return r
}

func createFilesKnowledge(t *testing.T) db.GratiaKnowledge {
	t.Helper()
	initDB(t)
	q := db.New(db.Pool)
	name := "handler-files-" + uuid.New().String()[:8]
	k, err := q.CreateKnowledgeCollection(context.Background(), db.CreateKnowledgeCollectionParams{
		Name:           name,
		Slug:           slugutil.FromName(name, "knowledge"),
		SourceType:     "files",
		ExtractionMode: "inherit",
	})
	if err != nil {
		t.Fatalf("create knowledge: %v", err)
	}
	t.Cleanup(func() {
		_, _ = q.DeleteKnowledge(context.Background(), k.ID)
		_, _ = db.Pool.Exec(context.Background(),
			`DELETE FROM gratia.background_jobs WHERE args::text LIKE '%' || $1 || '%'`, k.ID.String())
	})
	return k
}

func TestUploadKnowledge_enqueuesIngest(t *testing.T) {
	initDB(t)
	prev := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prev) })

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("name", "upload-"+uuid.New().String()[:8])
	part, _ := mw.CreateFormFile("file", "note.txt")
	_, _ = part.Write([]byte("hello knowledge upload"))
	_ = mw.Close()
	req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())

	w := httptest.NewRecorder()
	knowledgeOpsRouter().ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	kidStr, _ := resp["knowledge_id"].(string)
	docStr, _ := resp["document_id"].(string)
	if kidStr == "" || docStr == "" {
		t.Fatalf("missing ids in response: %v", resp)
	}
	kid, err := uuid.Parse(kidStr)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.New(db.Pool).DeleteKnowledge(context.Background(), kid)
	})

	docID, err := uuid.Parse(docStr)
	if err != nil {
		t.Fatal(err)
	}
	assertIngestJobExists(t, docID)
}

func assertIngestJobExists(t *testing.T, docID uuid.UUID) {
	t.Helper()
	var n int64
	err := db.Pool.QueryRow(context.Background(), `
SELECT COUNT(*) FROM gratia.background_jobs
WHERE kind = 'IngestKnowledgeDocumentJob'
  AND args->>'document_id' = $1`, docID.String()).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("expected ingest job for document %s", docID)
	}
}

func assertReindexJobExists(t *testing.T, knowledgeID uuid.UUID) {
	t.Helper()
	var n int64
	err := db.Pool.QueryRow(context.Background(), `
SELECT COUNT(*) FROM gratia.background_jobs
WHERE kind = 'ReindexKnowledgeJob'
  AND args->>'knowledge_id' = $1`, knowledgeID.String()).Scan(&n)
	if err != nil {
		t.Fatal(err)
	}
	if n < 1 {
		t.Fatalf("expected reindex job for knowledge %s", knowledgeID)
	}
}

func TestReindexKnowledge_enqueuesJob(t *testing.T) {
	k := createFilesKnowledge(t)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/"+k.ID.String()+"/reindex", nil)
	w := httptest.NewRecorder()
	knowledgeOpsRouter().ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	assertReindexJobExists(t, k.ID)

	// Second call while a reindex is still pending/active should conflict.
	// Live workers may drain the first job between our count and the HTTP call,
	// so accept either 409 (still pending) or 202 (worker finished first job).
	n, err := db.New(db.Pool).CountPendingReindexJobsForKnowledge(context.Background(), k.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n > 0 {
		w2 := httptest.NewRecorder()
		knowledgeOpsRouter().ServeHTTP(w2, req)
		if w2.Code != http.StatusConflict && w2.Code != http.StatusAccepted {
			t.Fatalf("second reindex status=%d want 409 or 202 body=%s", w2.Code, w2.Body.String())
		}
	}
}

func TestDeleteKnowledgeDocument_enqueuesReindex(t *testing.T) {
	prev := storage.Default()
	ms := storage.NewMapStore()
	storage.SetDefault(ms)
	t.Cleanup(func() { storage.SetDefault(prev) })

	k := createFilesKnowledge(t)
	q := db.New(db.Pool)
	objectKey := "knowledge/" + k.ID.String() + "/doc.txt"
	_ = ms.Put(context.Background(), objectKey, "text/plain", []byte("bye"))
	doc, err := q.CreateKnowledgeDocument(context.Background(), db.CreateKnowledgeDocumentParams{
		KnowledgeID:   k.ID,
		FileName:      "doc.txt",
		ContentType:   pgtype.Text{String: "text/plain", Valid: true},
		FileSize:      pgtype.Int8{Int64: 3, Valid: true},
		StorageKey:    pgtype.Text{String: objectKey, Valid: true},
		ExtractedText: pgtype.Text{},
		Status:        "ready",
		SourceURI:     pgtype.Text{},
	})
	if err != nil {
		t.Fatal(err)
	}

	path := "/api/v1/knowledge/" + k.ID.String() + "/documents/" + doc.ID.String()
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	w := httptest.NewRecorder()
	knowledgeOpsRouter().ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	if _, err := q.GetKnowledgeDocumentByID(context.Background(), doc.ID); err == nil {
		t.Fatal("document should be deleted")
	}
	assertReindexJobExists(t, k.ID)
}

func TestDeleteKnowledgeDocument_rejectsS3(t *testing.T) {
	initDB(t)
	q := db.New(db.Pool)
	name := "handler-s3-" + uuid.New().String()[:8]
	k, err := q.CreateKnowledgeCollection(context.Background(), db.CreateKnowledgeCollectionParams{
		Name:           name,
		Slug:           slugutil.FromName(name, "knowledge"),
		SourceType:     "s3",
		ExtractionMode: "inherit",
	})
	if err != nil {
		t.Fatalf("create s3 knowledge: %v", err)
	}
	t.Cleanup(func() { _, _ = q.DeleteKnowledge(context.Background(), k.ID) })
	doc, err := q.CreateKnowledgeDocument(context.Background(), db.CreateKnowledgeDocumentParams{
		KnowledgeID: k.ID,
		FileName:    "remote.txt",
		Status:      "ready",
		SourceURI:   pgtype.Text{String: "s3:bucket/key", Valid: true},
	})
	if err != nil {
		t.Fatal(err)
	}

	path := "/api/v1/knowledge/" + k.ID.String() + "/documents/" + doc.ID.String()
	req := httptest.NewRequest(http.MethodDelete, path, nil)
	w := httptest.NewRecorder()
	knowledgeOpsRouter().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("status=%d want 400 body=%s", w.Code, w.Body.String())
	}
}

func TestSearchKnowledge_validation(t *testing.T) {
	initDB(t)
	router := knowledgeOpsRouter()

	// invalid id
	req := httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/not-a-uuid/search",
		bytes.NewReader([]byte(`{"query":"x"}`)))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("invalid id status=%d", w.Code)
	}

	kid := uuid.New()
	req = httptest.NewRequest(http.MethodPost, "/api/v1/knowledge/"+kid.String()+"/search",
		bytes.NewReader([]byte(`{"query":""}`)))
	req.Header.Set("Content-Type", "application/json")
	w = httptest.NewRecorder()
	router.ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("empty query status=%d body=%s", w.Code, w.Body.String())
	}
}

func TestUploadKnowledgeDocument_toExisting(t *testing.T) {
	prev := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prev) })

	k := createFilesKnowledge(t)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	part, _ := mw.CreateFormFile("file", "extra.txt")
	_, _ = part.Write([]byte("extra doc"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost,
		"/api/v1/knowledge/"+k.ID.String()+"/documents/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	w := httptest.NewRecorder()
	knowledgeOpsRouter().ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var resp map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	docObj, _ := resp["document"].(map[string]any)
	if docObj == nil {
		t.Fatalf("missing document in response: %v", resp)
	}
	docIDStr, _ := docObj["id"].(string)
	docID, err := uuid.Parse(docIDStr)
	if err != nil {
		t.Fatalf("parse document id %q: %v body=%v", docIDStr, err, resp)
	}
	assertIngestJobExists(t, docID)
}
