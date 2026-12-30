package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"gratia/internal/db"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/pgvector/pgvector-go"
)

// Deleting one document must remove its chunks and embeddings immediately, so a
// chunk of a deleted (group-restricted) document cannot be retrieved before the reindex.
func TestDeleteKnowledgeDocument_removesChunksAndEmbeddings(t *testing.T) {
	prev := storage.Default()
	storage.SetDefault(storage.NewMapStore())
	t.Cleanup(func() { storage.SetDefault(prev) })

	k := createFilesKnowledge(t)
	ctx := context.Background()
	q := db.New(db.Pool)
	mkDoc := func(name, text string) uuid.UUID {
		doc, err := q.CreateKnowledgeDocument(ctx, db.CreateKnowledgeDocumentParams{
			KnowledgeID: k.ID, FileName: name, Status: "ready",
			ExtractedText: pgtype.Text{String: text, Valid: true},
		})
		if err != nil {
			t.Fatal(err)
		}
		return doc.ID
	}
	secret := mkDoc("secret.txt", "secreto restringido zanzibar")
	kept := mkDoc("kept.txt", "documento publico zanzibar")
	if _, err := db.Pool.Exec(ctx, "UPDATE gratia.knowledge_documents SET allowed_groups = ARRAY[gen_random_uuid()] WHERE id = $1", secret); err != nil {
		t.Fatal(err)
	}
	mkChunk := func(doc uuid.NullUUID, ord int32, text string) uuid.UUID {
		c, err := q.CreateChunk(ctx, db.CreateChunkParams{KnowledgeID: k.ID, Ord: ord, Content: text, CharCount: int32(len(text)), DocumentID: doc})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Pool.Exec(ctx, "INSERT INTO gratia.chunk_embeddings (chunk_id, embedding_model, embedding_dim, embedding, knowledge_id) VALUES ($1, 'test/del/3', 3, $2, $3)",
			c.ID, pgvector.NewVector([]float32{0.1, 0.2, 0.3}), k.ID); err != nil {
			t.Fatal(err)
		}
		return c.ID
	}
	secretChunk := mkChunk(uuid.NullUUID{UUID: secret, Valid: true}, 0, "secreto restringido zanzibar")
	keptChunk := mkChunk(uuid.NullUUID{UUID: kept, Valid: true}, 1, "documento publico zanzibar")
	legacyChunk := mkChunk(uuid.NullUUID{}, 2, "fragmento sin documento zanzibar")

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/knowledge/"+k.ID.String()+"/documents/"+secret.String(), nil)
	w := httptest.NewRecorder()
	knowledgeOpsRouter().ServeHTTP(w, req)
	if w.Code != http.StatusAccepted {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}

	count := func(sql string, args ...any) int {
		var n int
		if err := db.Pool.QueryRow(ctx, sql, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if n := count("SELECT count(*) FROM gratia.knowledge_chunks WHERE id = $1", secretChunk); n != 0 {
		t.Errorf("deleted document chunk still present (%d)", n)
	}
	if n := count("SELECT count(*) FROM gratia.chunk_embeddings WHERE chunk_id = $1", secretChunk); n != 0 {
		t.Errorf("deleted document embedding still present (%d)", n)
	}
	for _, id := range []uuid.UUID{keptChunk, legacyChunk} {
		if n := count("SELECT count(*) FROM gratia.knowledge_chunks WHERE id = $1", id); n != 1 {
			t.Errorf("unrelated chunk %s removed", id)
		}
	}

	hits, err := vectorrepo.NewVectorRepo(db.Pool).SearchHybridChunksWithDocACL(ctx, pgvector.NewVector([]float32{0.1, 0.2, 0.3}), "test/del/3", []uuid.UUID{k.ID}, "zanzibar", 10, []uuid.UUID{}, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hits {
		if h.ID == secretChunk {
			t.Errorf("chunk of deleted restricted document is still retrievable")
		}
	}
}
