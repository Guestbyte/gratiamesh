package vectorrepo

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/google/uuid"
)

// DefaultPartialMinChunks is used when app_settings has no override.
const DefaultPartialMinChunks = 5000

// PartialMinChunks overrides gratia.app_settings.hnsw_partial_min_chunks when
// it differs from DefaultPartialMinChunks. Tests set it to 1. Production
// leaves the default and reads the settings column.
var PartialMinChunks = DefaultPartialMinChunks

// modelPattern is the only character set allowed in an index predicate.
// CREATE INDEX cannot take a bound parameter for the expression, so the
// model string is inlined after this check.
var modelPattern = regexp.MustCompile(`^[A-Za-z0-9_.:@/+-]{1,128}$`)

// IndexName is a stable identifier for one (model, dimension) partial HNSW index.
func IndexName(model string, dim int) (string, error) {
	if err := ValidateModel(model); err != nil {
		return "", err
	}
	if dim <= 0 || dim > 16000 {
		return "", fmt.Errorf("hnsw: invalid embedding dim %d", dim)
	}
	sum := sha256.Sum256([]byte(model + "\x00" + strconv.Itoa(dim)))
	return "chunk_emb_hnsw_" + hex.EncodeToString(sum[:8]), nil
}

// KnowledgeIndexName is the partial HNSW index for one collection.
func KnowledgeIndexName(knowledgeID uuid.UUID, model string, dim int) (string, error) {
	if knowledgeID == uuid.Nil {
		return "", fmt.Errorf("hnsw: knowledge id is required")
	}
	if err := ValidateModel(model); err != nil {
		return "", err
	}
	if dim <= 0 || dim > 16000 {
		return "", fmt.Errorf("hnsw: invalid embedding dim %d", dim)
	}
	sum := sha256.Sum256([]byte(knowledgeID.String() + "\x00" + model + "\x00" + strconv.Itoa(dim)))
	return "chunk_emb_hnsw_k_" + hex.EncodeToString(sum[:8]), nil
}

// ValidateModel rejects quotes, spaces, and other characters that must not
// be interpolated into CREATE INDEX.
func ValidateModel(model string) error {
	if !modelPattern.MatchString(model) {
		return fmt.Errorf("hnsw: embedding model %q is not a safe index predicate", model)
	}
	return nil
}

// CreateIndexSQL returns a CREATE INDEX CONCURRENTLY statement for one
// partial HNSW index. m and efConstruction are clamped to pgvector's
// useful range. The statement must run outside a transaction.
func CreateIndexSQL(model string, dim, m, efConstruction int) (string, error) {
	name, err := IndexName(model, dim)
	if err != nil {
		return "", err
	}
	m, efConstruction = clampHNSW(m, efConstruction)
	quoted := strings.ReplaceAll(model, "'", "")
	return fmt.Sprintf(
		`CREATE INDEX CONCURRENTLY IF NOT EXISTS %s ON gratia.chunk_embeddings USING hnsw ((embedding::vector(%d)) vector_cosine_ops) WITH (m = %d, ef_construction = %d) WHERE embedding_model = '%s' AND embedding_dim = %d`,
		name, dim, m, efConstruction, quoted, dim,
	), nil
}

// CreateKnowledgeIndexSQL is the per-collection partial HNSW.
func CreateKnowledgeIndexSQL(knowledgeID uuid.UUID, model string, dim, m, efConstruction int) (string, error) {
	name, err := KnowledgeIndexName(knowledgeID, model, dim)
	if err != nil {
		return "", err
	}
	m, efConstruction = clampHNSW(m, efConstruction)
	quoted := strings.ReplaceAll(model, "'", "")
	return fmt.Sprintf(
		`CREATE INDEX CONCURRENTLY IF NOT EXISTS %s ON gratia.chunk_embeddings USING hnsw ((embedding::vector(%d)) vector_cosine_ops) WITH (m = %d, ef_construction = %d) WHERE knowledge_id = '%s' AND embedding_model = '%s' AND embedding_dim = %d`,
		name, dim, m, efConstruction, knowledgeID.String(), quoted, dim,
	), nil
}

func clampHNSW(m, efConstruction int) (int, int) {
	if m < 2 {
		m = 16
	}
	if m > 100 {
		m = 100
	}
	if efConstruction < 4 {
		efConstruction = 64
	}
	if efConstruction > 400 {
		efConstruction = 400
	}
	return m, efConstruction
}

// EfSearch picks the session hnsw.ef_search. It is never below the dense
// branch width (2k) so the index can return that many neighbors.
func EfSearch(configured, limitK int) int {
	if configured < 1 {
		configured = 40
	}
	need := limitK * 2
	if need < 1 {
		need = 1
	}
	if configured < need {
		return need
	}
	if configured > 1000 {
		return 1000
	}
	return configured
}
