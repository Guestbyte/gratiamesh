package knowledgesvc

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestIndexedBytesTotal(t *testing.T) {
	require.Equal(t, int64(300), IndexedBytesTotal(100, 150, 50))
}

func TestStorageStatsIndexedSum(t *testing.T) {
	stats := KnowledgeStorageStats{
		SourceBytes:     1_000_000,
		ExtractedBytes:  200_000,
		ChunksBytes:     180_000,
		EmbeddingsBytes: 400_000,
	}
	stats.IndexedBytes = IndexedBytesTotal(stats.ExtractedBytes, stats.ChunksBytes, stats.EmbeddingsBytes)
	require.Equal(t, int64(780_000), stats.IndexedBytes)
	require.Equal(t, int64(1_000_000), stats.SourceBytes)
}
