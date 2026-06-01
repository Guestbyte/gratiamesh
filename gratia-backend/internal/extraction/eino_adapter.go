package extraction

import (
	"context"
	"fmt"

	"gratia/internal/db"
	"gratia/internal/repository/vectorrepo"

	"github.com/cloudwego/eino/components/indexer"
	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
	"github.com/pgvector/pgvector-go"
)

func mustParseUUID(s string) uuid.UUID {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil
	}
	return id
}

type Embedder interface {
	Embed(ctx context.Context, text string) (pgvector.Vector, error)
	EmbedBatch(ctx context.Context, texts []string) ([]pgvector.Vector, error)
}

type EinoChunkIndexer struct {
	queries        *db.Queries
	vectors        *vectorrepo.VectorRepo
	embedder       Embedder
	embeddingModel string
}

func NewEinoChunkIndexer(queries *db.Queries, vectors *vectorrepo.VectorRepo, embedder Embedder, embeddingModel string) *EinoChunkIndexer {
	return &EinoChunkIndexer{
		queries:        queries,
		vectors:        vectors,
		embedder:       embedder,
		embeddingModel: embeddingModel,
	}
}

func (e *EinoChunkIndexer) Store(ctx context.Context, docs []*schema.Document, opts ...indexer.Option) ([]string, error) {
	if len(docs) == 0 {
		return nil, nil
	}

	texts := make([]string, 0, len(docs))
	for _, d := range docs {
		texts = append(texts, d.Content)
	}

	embeddings, err := e.embedder.EmbedBatch(ctx, texts)
	if err != nil {
		return nil, fmt.Errorf("embed batch: %w", err)
	}

	chunkIDs := make([]string, 0, len(docs))
	for i, doc := range docs {
		var knowledgeID string
		if doc.MetaData != nil {
			if v, ok := doc.MetaData["knowledge_id"].(string); ok {
				knowledgeID = v
			}
		}

		chunk, err := e.queries.CreateChunk(ctx, db.CreateChunkParams{
			KnowledgeID: mustParseUUID(knowledgeID),
			Ord:         int32(i),
			Content:     doc.Content,
			CharCount:   int32(len(doc.Content)),
		})
		if err != nil {
			return nil, fmt.Errorf("create chunk: %w", err)
		}

		_, err = e.queries.CreateEmbedding(ctx, db.CreateEmbeddingParams{
			ChunkID:        chunk.ID,
			EmbeddingModel: e.embeddingModel,
			EmbeddingDim:   int32(len(embeddings[i].Slice())),
			Embedding:      embeddings[i],
		})
		if err != nil {
			return nil, fmt.Errorf("create embedding: %w", err)
		}

		chunkIDs = append(chunkIDs, chunk.ID.String())
	}

	return chunkIDs, nil
}
