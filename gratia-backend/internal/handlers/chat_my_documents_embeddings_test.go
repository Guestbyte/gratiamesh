package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/knowledgesvc"
	"gratia/internal/storage"

	"github.com/google/uuid"
)

func TestMyDocumentsDefaultEmbeddings(t *testing.T) {
	initDB(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := db.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	var previous *string
	if err := db.Pool.QueryRow(ctx, "SELECT current_embedding_model FROM gratia.app_settings LIMIT 1").Scan(&previous); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(ctx, "UPDATE gratia.app_settings SET current_embedding_model = $1", previous)
	})
	setDefault := func(model string) {
		exec("UPDATE gratia.app_settings SET current_embedding_model = $1", model)
	}
	exec("INSERT INTO gratia.llm_providers (name, kind, enabled) VALUES ('azure', 'azure', true) ON CONFLICT (name) DO UPDATE SET enabled = true")
	addLLM := func(kind string, enabled bool) (uuid.UUID, string) {
		t.Helper()
		id := uuid.New()
		model := "emb-" + id.String()
		exec("INSERT INTO gratia.llms (id, name, provider, model_name, enabled, extra, created_at) VALUES ($1,$2,'azure',$2,$3,jsonb_build_object('gm',jsonb_build_object('type',$4::text)),clock_timestamp() + interval '1 hour')", id, model, enabled, kind)
		t.Cleanup(func() {
			_, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.knowledge WHERE embedding_llm_id=$1", id)
			_, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.llms WHERE id=$1", id)
		})
		return id, model
	}
	configured, configuredModel := addLLM("embeddings", true)
	explicit, _ := addLLM("embeddings", true)
	newest, _ := addLLM("embeddings", true)
	_, disabledModel := addLLM("embeddings", false)
	_, chatModel := addLLM("llm", true)

	owner := createTestUser(t, q, "emb")
	other := createTestUser(t, q, "emb-other")
	prevStore := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prevStore) })
	t.Cleanup(func() {
		_, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.background_jobs WHERE args->>'knowledge_id' IN (SELECT id::text FROM gratia.knowledge WHERE owner_user_id IN ($1,$2))", owner, other)
		_, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.knowledge WHERE owner_user_id IN ($1,$2)", owner, other)
	})

	check := func(id uuid.UUID, want uuid.UUID) {
		t.Helper()
		k, err := q.GetKnowledgeByID(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if want == uuid.Nil {
			if k.EmbeddingLLMID.Valid {
				t.Fatalf("knowledge %s embedding=%s, want NULL", id, k.EmbeddingLLMID.UUID)
			}
			return
		}
		if !k.EmbeddingLLMID.Valid || k.EmbeddingLLMID.UUID != want {
			t.Fatalf("knowledge %s embedding=%v, want %s", id, k.EmbeddingLLMID, want)
		}
	}
	upload := func() uuid.UUID {
		t.Helper()
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		part, _ := mw.CreateFormFile("file", "note-"+uuid.NewString()+".txt")
		_, _ = part.Write([]byte("personal document"))
		_ = mw.Close()
		req := httptest.NewRequest(http.MethodPost, "/api/v1/chat/my-documents", &buf)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		req = req.WithContext(auth.ContextWithUserID(req.Context(), owner))
		w := httptest.NewRecorder()
		UploadMyKnowledge(w, req)
		if w.Code != http.StatusAccepted {
			t.Fatalf("upload status=%d body=%s", w.Code, w.Body.String())
		}
		var resp map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
			t.Fatal(err)
		}
		id, _ := resp["knowledge_id"].(string)
		return uuid.MustParse(id)
	}

	setDefault("azure/" + configuredModel + "/3072")
	check(upload(), configured)
	setDefault("azure/" + chatModel)
	check(upload(), newest)

	legacy := createOwnerDoc(t, q, owner)
	busy := createOwnerDoc(t, q, owner)
	keep := createOwnerDoc(t, q, owner)
	otherDoc := createOwnerDoc(t, q, other)
	exec("UPDATE gratia.knowledge SET embedding_llm_id=$2 WHERE id=$1", keep.ID, explicit)
	exec("UPDATE gratia.knowledge SET index_started_at=now(), index_lock_owner='ingest' WHERE id=$1", busy.ID)
	for _, id := range []uuid.UUID{legacy.ID, busy.ID, keep.ID, otherDoc.ID} {
		exec("INSERT INTO gratia.knowledge_documents (knowledge_id,file_name,extracted_text,status) VALUES ($1,'old.txt','old text','ready')", id)
	}
	global := uuid.New()
	exec("INSERT INTO gratia.knowledge (id,name,slug,source_type) VALUES ($1,'global',$2,'files')", global, "global-"+global.String())
	t.Cleanup(func() { _, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.knowledge WHERE id=$1", global) })

	jobs := func(id uuid.UUID) int {
		t.Helper()
		var n int
		if err := db.Pool.QueryRow(ctx, "SELECT count(*) FROM gratia.background_jobs WHERE kind='ReindexKnowledgeJob' AND args->>'knowledge_id'=$1", id.String()).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	list := func() {
		t.Helper()
		w := httptest.NewRecorder()
		ListMyKnowledge(w, myDocsRequest(t, http.MethodGet, "/api/v1/chat/my-documents", owner.String(), ""))
		if w.Code != http.StatusOK {
			t.Fatalf("list status=%d body=%s", w.Code, w.Body.String())
		}
	}

	setDefault("azure/" + configuredModel + "/3072")

	// If queuing fails, the collection must remain unchanged for a later retry.
	var policyExists, wasPaused bool
	_ = db.Pool.QueryRow(ctx, "SELECT true, paused FROM gratia.background_job_kind_policy WHERE kind='ReindexKnowledgeJob'").Scan(&policyExists, &wasPaused)
	restorePolicy := func() {
		if policyExists {
			_, _ = db.Pool.Exec(ctx, "UPDATE gratia.background_job_kind_policy SET paused=$1 WHERE kind='ReindexKnowledgeJob'", wasPaused)
		} else {
			_, _ = db.Pool.Exec(ctx, "DELETE FROM gratia.background_job_kind_policy WHERE kind='ReindexKnowledgeJob'")
		}
	}
	t.Cleanup(restorePolicy)
	exec("INSERT INTO gratia.background_job_kind_policy (kind,paused) VALUES ('ReindexKnowledgeJob',true) ON CONFLICT (kind) DO UPDATE SET paused=true")
	if err := knowledgesvc.BackfillMyDocumentsEmbeddings(ctx, uuid.NullUUID{UUID: owner, Valid: true}); err == nil {
		t.Fatal("expected error when reindex jobs are paused")
	}
	check(legacy.ID, uuid.Nil)
	if jobs(legacy.ID) != 0 {
		t.Fatal("unexpected job while paused")
	}
	restorePolicy()

	list()
	list()
	check(legacy.ID, configured)
	check(busy.ID, uuid.Nil)
	check(keep.ID, explicit)
	check(otherDoc.ID, uuid.Nil)
	check(global, uuid.Nil)
	if jobs(legacy.ID) != 1 || jobs(busy.ID) != 0 || jobs(keep.ID) != 0 || jobs(otherDoc.ID) != 0 {
		t.Fatalf("unexpected reindex jobs: legacy=%d busy=%d keep=%d other=%d", jobs(legacy.ID), jobs(busy.ID), jobs(keep.ID), jobs(otherDoc.ID))
	}

	// Once the busy collection is free, retry with the active fallback because
	// the configured model is disabled.
	exec("UPDATE gratia.knowledge SET index_started_at=NULL, index_lock_owner=NULL WHERE id=$1", busy.ID)
	setDefault("azure/" + disabledModel)
	list()
	check(busy.ID, newest)
	check(legacy.ID, configured)
	if jobs(busy.ID) != 1 {
		t.Fatalf("busy retry jobs=%d", jobs(busy.ID))
	}

	// The other user's documents are backfilled when that user accesses them.
	w := httptest.NewRecorder()
	ListMyKnowledge(w, myDocsRequest(t, http.MethodGet, "/api/v1/chat/my-documents", other.String(), ""))
	if w.Code != http.StatusOK {
		t.Fatalf("other list status=%d body=%s", w.Code, w.Body.String())
	}
	check(otherDoc.ID, newest)
	check(global, uuid.Nil)
	if jobs(otherDoc.ID) != 1 {
		t.Fatalf("other user jobs=%d", jobs(otherDoc.ID))
	}

	// No enabled embedding model: uploading still stores the file for later indexing.
	exec("UPDATE gratia.llms SET enabled=false WHERE id=ANY($1)", []uuid.UUID{configured, explicit, newest})
	var remaining int
	if err := db.Pool.QueryRow(ctx, "SELECT count(*) FROM gratia.llms WHERE enabled AND extra->'gm'->>'type'='embeddings'").Scan(&remaining); err != nil {
		t.Fatal(err)
	}
	if remaining == 0 {
		pending := createOwnerDoc(t, q, owner)
		check(upload(), uuid.Nil)
		list()
		check(pending.ID, uuid.Nil)
	}
}
