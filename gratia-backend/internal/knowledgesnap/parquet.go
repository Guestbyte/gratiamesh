package knowledgesnap

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	"github.com/parquet-go/parquet-go"
)

// EmbeddingRow is one chunk vector. Content travels with the vector so an
// import can recreate chunks without calling an embedding API.
type EmbeddingRow struct {
	ChunkID   string    `parquet:"chunk_id"`
	Ord       int32     `parquet:"ord"`
	Content   string    `parquet:"content"`
	Embedding []float32 `parquet:"embedding,list"`
}

func writeParquet(rows []EmbeddingRow) ([]byte, error) {
	buf := new(bytes.Buffer)
	w := parquet.NewGenericWriter[EmbeddingRow](buf, parquet.Compression(&parquet.Zstd))
	if _, err := w.Write(rows); err != nil {
		return nil, fmt.Errorf("parquet write: %w", err)
	}
	if err := w.Close(); err != nil {
		return nil, fmt.Errorf("parquet close: %w", err)
	}
	return buf.Bytes(), nil
}

func readParquet(b []byte) ([]EmbeddingRow, error) {
	r := parquet.NewGenericReader[EmbeddingRow](bytes.NewReader(b))
	defer r.Close()
	var out []EmbeddingRow
	buf := make([]EmbeddingRow, 64)
	for {
		n, err := r.Read(buf)
		for i := 0; i < n; i++ {
			row := buf[i]
			row.Embedding = append([]float32(nil), row.Embedding...)
			out = append(out, row)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return out, nil
			}
			return nil, fmt.Errorf("parquet read: %w", err)
		}
	}
}
