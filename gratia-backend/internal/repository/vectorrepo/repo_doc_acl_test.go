package vectorrepo

import (
	"context"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

func TestSearchHybridChunks_DocumentAllowedGroups(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := NewVectorRepo(pool)
	ctx := context.Background()
	kid := setupVectorKnowledge(t, pool)

	gB := uuid.New()
	gC := uuid.New()

	createDoc := func(name string, allowed []uuid.UUID) uuid.UUID {
		var did uuid.UUID
		if err := pool.QueryRow(ctx,
			"INSERT INTO gratia.knowledge_documents (knowledge_id, file_name, status, allowed_groups) VALUES ($1, $2, 'ready', $3) RETURNING id",
			kid, name, allowed,
		).Scan(&did); err != nil {
			t.Fatalf("create doc %s: %v", name, err)
		}
		return did
	}

	docOpen := createDoc("open.txt", []uuid.UUID{})
	docB := createDoc("only-b.txt", []uuid.UUID{gB})
	docC := createDoc("only-c.txt", []uuid.UUID{gC})

	ord := int32(0)
	addChunk := func(docID uuid.UUID, text string, vec []float32) uuid.UUID {
		ord++
		ch, err := q.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: kid,
			DocumentID:  uuid.NullUUID{UUID: docID, Valid: true},
			Ord:         ord,
			Content:     text,
		})
		if err != nil {
			t.Fatalf("create chunk: %v", err)
		}
		if err := repo.BulkUpsertEmbeddings(ctx, kid, []uuid.UUID{ch.ID}, testEmbeddingModel, []pgvector.Vector{pgvector.NewVector(vec)}); err != nil {
			t.Fatalf("upsert emb: %v", err)
		}
		return ch.ID
	}

	// docC has the highest vector similarity [1,0,0], docB [0.9,0.1,0], docOpen [0.8,0.2,0]
	addChunk(docC, "confidential strategy alpha omega", []float32{1, 0, 0})
	addChunk(docB, "regional strategy alpha omega", []float32{0.9, 0.1, 0})
	addChunk(docOpen, "public strategy alpha omega", []float32{0.8, 0.2, 0})

	qvec := pgvector.NewVector([]float32{1, 0, 0})

	// User in gB with topK=2: docC must be excluded BEFORE LIMIT, so top-2 returns docB + docOpen!
	chunksB, err := repo.SearchHybridChunksWithDocACL(ctx, qvec, testEmbeddingModel, []uuid.UUID{kid}, "strategy alpha", 2, []uuid.UUID{gB}, false)
	if err != nil {
		t.Fatalf("search gB: %v", err)
	}
	if len(chunksB) != 2 {
		t.Fatalf("expected 2 chunks filling top-K for gB, got %d", len(chunksB))
	}
	for _, c := range chunksB {
		if c.DocumentID.UUID == docC {
			t.Fatalf("leaked restricted docC to gB")
		}
	}

	// User with no groups (and default SearchHybridChunks): only docOpen
	chunksAnon, err := repo.SearchHybridChunks(ctx, qvec, testEmbeddingModel, []uuid.UUID{kid}, "strategy alpha", 5)
	if err != nil {
		t.Fatalf("search anon: %v", err)
	}
	if len(chunksAnon) != 1 || chunksAnon[0].DocumentID.UUID != docOpen {
		t.Fatalf("expected only open doc for anon, got %+v", chunksAnon)
	}

	// Admin (bypass=true): sees all 3
	chunksAdmin, err := repo.SearchHybridChunksWithDocACL(ctx, qvec, testEmbeddingModel, []uuid.UUID{kid}, "strategy alpha", 5, nil, true)
	if err != nil {
		t.Fatalf("search admin: %v", err)
	}
	if len(chunksAdmin) != 3 {
		t.Fatalf("expected 3 chunks for admin, got %d", len(chunksAdmin))
	}
}
