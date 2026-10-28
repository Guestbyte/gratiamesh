package vectorrepo

import (
	"context"
	"testing"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

func TestSearchHybridChunks_findsExactIdentifierOutsideDenseAndTrigramPools(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := NewVectorRepo(pool)
	ctx := context.Background()
	kid := setupVectorKnowledge(t, pool)

	const query = "CVE-2024-1234"
	targetContent := "Archived security incident record for advisory CVE-2024-1234 with remediation notes."
	target, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: kid, Ord: 0, Content: targetContent, CharCount: int32(len(targetContent)),
	})
	if err != nil {
		t.Fatalf("create identifier chunk: %v", err)
	}

	// Keep the identifier outside the dense candidate pool while placing six
	// semantically unrelated chunks closer to the query embedding.
	vectors := []pgvector.Vector{
		pgvector.NewVector([]float32{1, 0, 0}),
		pgvector.NewVector([]float32{0.99, 0.141, 0}),
		pgvector.NewVector([]float32{0.97, 0.243, 0}),
		pgvector.NewVector([]float32{0.94, 0.341, 0}),
		pgvector.NewVector([]float32{0.9, 0.436, 0}),
		pgvector.NewVector([]float32{0.85, 0.527, 0}),
	}
	chunkIDs := make([]uuid.UUID, 0, len(vectors)+1)
	chunkIDs = append(chunkIDs, target.ID)
	contents := []string{
		"customer acquisition channels and campaign metrics",
		"customer onboarding workflow and lifecycle analysis",
		"retention strategy for enterprise customer accounts",
		"quarterly growth planning for product adoption",
		"sales funnel analysis and conversion optimization",
		"market research summary for customer segments",
	}
	for i, content := range contents {
		chunk, err := q.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: kid, Ord: int32(i + 1), Content: content, CharCount: int32(len(content)),
		})
		if err != nil {
			t.Fatalf("create distractor chunk %d: %v", i, err)
		}
		chunkIDs = append(chunkIDs, chunk.ID)
	}
	chunkVectors := append([]pgvector.Vector{pgvector.NewVector([]float32{0, 1, 0})}, vectors...)
	if err := repo.BulkUpsertEmbeddings(ctx, kid, chunkIDs, testEmbeddingModel, chunkVectors); err != nil {
		t.Fatalf("insert embeddings: %v", err)
	}

	var generatedMatch, trigramMatch, ginIndexExists bool
	if err := pool.QueryRow(ctx, `
		SELECT search_vector @@ plainto_tsquery('simple', $2), content % $2,
		       to_regclass('gratia.knowledge_chunks_search_vector_gin') IS NOT NULL
		FROM gratia.knowledge_chunks WHERE id = $1`, target.ID, query).Scan(&generatedMatch, &trigramMatch, &ginIndexExists); err != nil {
		t.Fatalf("check generated search vector and GIN index: %v", err)
	}
	if !generatedMatch {
		t.Fatal("expected generated search_vector to match the exact identifier")
	}
	if !ginIndexExists {
		t.Fatal("expected GIN index on generated search_vector")
	}
	if trigramMatch {
		t.Fatal("test setup error: identifier chunk unexpectedly matches pg_trgm query")
	}

	chunks, err := repo.SearchHybridChunks(ctx, pgvector.NewVector([]float32{1, 0, 0}), testEmbeddingModel, []uuid.UUID{kid}, query, 2)
	if err != nil {
		t.Fatalf("search hybrid: %v", err)
	}
	for _, chunk := range chunks {
		if chunk.ID == target.ID {
			return
		}
	}
	t.Fatalf("expected exact identifier chunk %s outside dense/trigram pools; got %v", target.ID, chunkIDsForTest(chunks))
}

func TestSearchHybridChunks_emptyLexicalBranchesKeepDenseResults(t *testing.T) {
	pool := testPool(t)
	q := db.New(pool)
	repo := NewVectorRepo(pool)
	ctx := context.Background()
	kid := setupVectorKnowledge(t, pool)

	chunk, err := q.CreateChunk(ctx, db.CreateChunkParams{
		KnowledgeID: kid, Ord: 0, Content: "semantic neighbor without matching terms", CharCount: 42,
	})
	if err != nil {
		t.Fatal(err)
	}
	vec := pgvector.NewVector([]float32{1, 0, 0})
	if err := repo.BulkUpsertEmbeddings(ctx, kid, []uuid.UUID{chunk.ID}, testEmbeddingModel, []pgvector.Vector{vec}); err != nil {
		t.Fatal(err)
	}

	chunks, err := repo.SearchHybridChunks(ctx, vec, testEmbeddingModel, []uuid.UUID{kid}, "unrelated-zqxwv-identifier", 5)
	if err != nil {
		t.Fatalf("search with empty lexical branches: %v", err)
	}
	if len(chunks) == 0 || chunks[0].ID != chunk.ID {
		t.Fatalf("expected dense result when lexical branches are empty, got %v", chunkIDsForTest(chunks))
	}
}

func chunkIDsForTest(chunks []Chunk) []uuid.UUID {
	ids := make([]uuid.UUID, len(chunks))
	for i, chunk := range chunks {
		ids[i] = chunk.ID
	}
	return ids
}
