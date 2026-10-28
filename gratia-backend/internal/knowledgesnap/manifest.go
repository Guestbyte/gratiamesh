package knowledgesnap

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

const schemaVersion = 1

// ErrModelMismatch is permanent: the snapshot's embedding model or dimension
// does not match the destination. Callers must not re-embed.
var ErrModelMismatch = errors.New("embedding model mismatch")

// Manifest is the JSON sidecar stored next to embeddings.parquet.
type Manifest struct {
	SchemaVersion   int    `json:"schema_version"`
	KnowledgeID     string `json:"knowledge_id"`
	EmbeddingModel  string `json:"embedding_model"`
	EmbeddingDim    int    `json:"embedding_dim"`
	Distance        string `json:"distance"`
	RowCount        int    `json:"row_count"`
	ContentIncluded bool   `json:"content_included"`
	CreatedAt       string `json:"created_at"`
	ContentSHA256   string `json:"content_sha256"`
}

// Snapshot is one entry in the per-knowledge index.
type Snapshot struct {
	Version        string `json:"version"`
	EmbeddingModel string `json:"embedding_model"`
	EmbeddingDim   int    `json:"embedding_dim"`
	RowCount       int    `json:"row_count"`
	CreatedAt      string `json:"created_at"`
	Slug           string `json:"slug"`
}

// Gate rejects a restore when the destination model or a known dimension differs.
// destDim 0 means the destination has no vectors yet, so only the model key is checked.
func Gate(m Manifest, storageKey string, destDim int) error {
	if m.EmbeddingModel != storageKey || (destDim > 0 && m.EmbeddingDim != destDim) {
		got := destDim
		if got == 0 {
			got = m.EmbeddingDim
		}
		return fmt.Errorf("%w: snapshot %s/%d vs collection %s/%d", ErrModelMismatch, m.EmbeddingModel, m.EmbeddingDim, storageKey, got)
	}
	return nil
}

func modelSlug(model string) string {
	var b strings.Builder
	for _, r := range model {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	s := b.String()
	if s == "" {
		s = "model"
	}
	if len(s) > 80 {
		s = s[:80]
	}
	return s
}

func newVersion() string {
	return time.Now().UTC().Format("20060102T150405Z") + "-" + uuid.New().String()[:8]
}

func indexKey(id uuid.UUID) string {
	return "knowledge/" + id.String() + "/snapshots/index.json"
}

func prefix(id uuid.UUID, slug, version string) string {
	return "knowledge/" + id.String() + "/snapshots/" + slug + "/" + version
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
