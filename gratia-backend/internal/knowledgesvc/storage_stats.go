package knowledgesvc

import (
	"context"

	"gratia/internal/db"

	"github.com/google/uuid"
)

// KnowledgeStorageStats summarizes on-disk / in-DB footprint for one collection.
type KnowledgeStorageStats struct {
	SourceBytes     int64 `json:"source_bytes"`
	ExtractedBytes  int64 `json:"extracted_bytes"`
	ChunksBytes     int64 `json:"chunks_bytes"`
	ChunkCount      int64 `json:"chunk_count"`
	EmbeddingsBytes int64 `json:"embeddings_bytes"`
	EmbeddingCount  int64 `json:"embedding_count"`
	IndexedBytes    int64 `json:"indexed_bytes"`
}

// IndexedBytesTotal is extracted text + chunk bodies + vector payloads stored in Postgres.
func IndexedBytesTotal(extracted, chunks, embeddings int64) int64 {
	return extracted + chunks + embeddings
}

// StorageStatsForKnowledgeIDs batch-loads storage stats for list/detail enrichment.
func StorageStatsForKnowledgeIDs(ctx context.Context, q *db.Queries, ids []uuid.UUID) (map[uuid.UUID]KnowledgeStorageStats, error) {
	out := make(map[uuid.UUID]KnowledgeStorageStats, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	for _, id := range ids {
		out[id] = KnowledgeStorageStats{}
	}

	docRows, err := q.ListKnowledgeDocumentStorageStats(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range docRows {
		s := out[r.KnowledgeID]
		s.SourceBytes = r.SourceBytes
		s.ExtractedBytes = r.ExtractedBytes
		out[r.KnowledgeID] = s
	}

	chunkRows, err := q.ListKnowledgeChunkStorageStats(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range chunkRows {
		s := out[r.KnowledgeID]
		s.ChunksBytes = r.ChunksBytes
		s.ChunkCount = r.ChunkCount
		out[r.KnowledgeID] = s
	}

	embRows, err := q.ListKnowledgeEmbeddingStorageStats(ctx, ids)
	if err != nil {
		return nil, err
	}
	for _, r := range embRows {
		s := out[r.KnowledgeID]
		s.EmbeddingsBytes = r.EmbeddingsBytes
		s.EmbeddingCount = r.EmbeddingCount
		out[r.KnowledgeID] = s
	}

	for id, s := range out {
		s.IndexedBytes = IndexedBytesTotal(s.ExtractedBytes, s.ChunksBytes, s.EmbeddingsBytes)
		out[id] = s
	}
	return out, nil
}
