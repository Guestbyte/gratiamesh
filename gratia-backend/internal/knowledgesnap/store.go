package knowledgesnap

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/embedding"
	"gratia/internal/repository/vectorrepo"
	"gratia/internal/storage"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/pgvector/pgvector-go"
)

// ponytail: snapshots are read fully into memory. Spill to a temp file if a
// collection's parquet exceeds this.
const maxSnapshotBytes int64 = 1 << 30

type indexFile struct {
	Snapshots []Snapshot `json:"snapshots"`
}

// Export reads one knowledge's vectors and writes embeddings.parquet + manifest.json.
func Export(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, store storage.Store, knowledgeID uuid.UUID) (Snapshot, error) {
	if store == nil || !store.Enabled() {
		return Snapshot{}, fmt.Errorf("object storage disabled")
	}
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return Snapshot{}, fmt.Errorf("knowledge: %w", err)
	}
	spec, err := embedding.ResolveForKnowledge(ctx, q, k)
	if err != nil {
		return Snapshot{}, err
	}
	rows, err := loadRows(ctx, pool, knowledgeID, spec.StorageKey)
	if err != nil {
		return Snapshot{}, err
	}
	if len(rows) == 0 {
		return Snapshot{}, fmt.Errorf("no embeddings to snapshot")
	}
	dim := len(rows[0].Embedding)
	body, err := writeParquet(rows)
	if err != nil {
		return Snapshot{}, err
	}
	now := time.Now().UTC().Format(time.RFC3339)
	man := Manifest{
		SchemaVersion:   schemaVersion,
		KnowledgeID:     knowledgeID.String(),
		EmbeddingModel:  spec.StorageKey,
		EmbeddingDim:    dim,
		Distance:        "cosine",
		RowCount:        len(rows),
		ContentIncluded: true,
		CreatedAt:       now,
		ContentSHA256:   sha256Hex(body),
	}
	raw, err := json.Marshal(man)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{
		Version:        newVersion(),
		EmbeddingModel: spec.StorageKey,
		EmbeddingDim:   dim,
		RowCount:       len(rows),
		CreatedAt:      now,
		Slug:           modelSlug(spec.StorageKey),
	}
	base := prefix(knowledgeID, snap.Slug, snap.Version)
	if err := store.Put(ctx, base+"/embeddings.parquet", "application/vnd.apache.parquet", body); err != nil {
		return Snapshot{}, err
	}
	if err := store.Put(ctx, base+"/manifest.json", "application/json", raw); err != nil {
		return Snapshot{}, err
	}
	if err := appendIndex(ctx, store, knowledgeID, snap); err != nil {
		return Snapshot{}, err
	}
	return snap, nil
}

// CheckRestore reports a model or dimension mismatch before any write.
func CheckRestore(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, store storage.Store, knowledgeID uuid.UUID, version string) error {
	man, _, err := loadBundle(ctx, store, knowledgeID, version)
	if err != nil {
		return err
	}
	spec, dim, err := destSpec(ctx, pool, q, knowledgeID)
	if err != nil {
		return err
	}
	return Gate(man, spec.StorageKey, dim)
}

// Restore reloads vectors for an existing knowledge. A model or dimension
// mismatch returns ErrModelMismatch and does not write embeddings.
func Restore(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, store storage.Store, knowledgeID uuid.UUID, version string) error {
	man, rows, err := loadBundle(ctx, store, knowledgeID, version)
	if err != nil {
		return err
	}
	spec, dim, err := destSpec(ctx, pool, q, knowledgeID)
	if err != nil {
		return err
	}
	if err := Gate(man, spec.StorageKey, dim); err != nil {
		return err
	}
	return writeRows(ctx, pool, knowledgeID, man.EmbeddingModel, rows, true, true)
}

func destSpec(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, knowledgeID uuid.UUID) (embedding.ModelSpec, int, error) {
	k, err := q.GetKnowledgeByID(ctx, knowledgeID)
	if err != nil {
		return embedding.ModelSpec{}, 0, fmt.Errorf("knowledge: %w", err)
	}
	spec, err := embedding.ResolveForKnowledge(ctx, q, k)
	if err != nil {
		return embedding.ModelSpec{}, 0, err
	}
	dim, err := existingDim(ctx, pool, knowledgeID, spec.StorageKey)
	if err != nil {
		return embedding.ModelSpec{}, 0, err
	}
	return spec, dim, nil
}

// List returns snapshots newest first. A missing index is an empty list.
func List(ctx context.Context, store storage.Store, knowledgeID uuid.UUID) ([]Snapshot, error) {
	if store == nil || !store.Enabled() {
		return []Snapshot{}, nil
	}
	idx, err := readIndex(ctx, store, knowledgeID)
	if err != nil {
		return nil, err
	}
	if idx.Snapshots == nil {
		return []Snapshot{}, nil
	}
	return idx.Snapshots, nil
}

// Delete removes one snapshot's objects and its index entry.
func Delete(ctx context.Context, store storage.Store, knowledgeID uuid.UUID, version string) error {
	idx, err := readIndex(ctx, store, knowledgeID)
	if err != nil {
		return err
	}
	var keep []Snapshot
	var found Snapshot
	ok := false
	for _, s := range idx.Snapshots {
		if s.Version == version {
			found, ok = s, true
			continue
		}
		keep = append(keep, s)
	}
	if !ok {
		return fmt.Errorf("snapshot %s not found", version)
	}
	base := prefix(knowledgeID, found.Slug, found.Version)
	_ = store.Delete(ctx, base+"/embeddings.parquet")
	_ = store.Delete(ctx, base+"/manifest.json")
	idx.Snapshots = keep
	return writeIndex(ctx, store, knowledgeID, idx)
}

// Zip packs embeddings.parquet and manifest.json for download or import.
func Zip(ctx context.Context, store storage.Store, knowledgeID uuid.UUID, version string) ([]byte, error) {
	snap, err := find(ctx, store, knowledgeID, version)
	if err != nil {
		return nil, err
	}
	base := prefix(knowledgeID, snap.Slug, snap.Version)
	pq, _, err := store.GetLimited(ctx, base+"/embeddings.parquet", maxSnapshotBytes)
	if err != nil {
		return nil, err
	}
	man, _, err := store.GetLimited(ctx, base+"/manifest.json", maxSnapshotBytes)
	if err != nil {
		return nil, err
	}
	buf := new(bytes.Buffer)
	zw := zip.NewWriter(buf)
	if err := writeZip(zw, "embeddings.parquet", pq); err != nil {
		return nil, err
	}
	if err := writeZip(zw, "manifest.json", man); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// OpenZip reads a bundle produced by Zip.
func OpenZip(b []byte) (Manifest, []EmbeddingRow, error) {
	zr, err := zip.NewReader(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return Manifest{}, nil, fmt.Errorf("zip: %w", err)
	}
	var manRaw, pq []byte
	for _, f := range zr.File {
		base := path.Base(f.Name)
		if base != "manifest.json" && base != "embeddings.parquet" {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return Manifest{}, nil, err
		}
		body, err := io.ReadAll(io.LimitReader(rc, maxSnapshotBytes))
		rc.Close()
		if err != nil {
			return Manifest{}, nil, err
		}
		if base == "manifest.json" {
			manRaw = body
		} else {
			pq = body
		}
	}
	if manRaw == nil || pq == nil {
		return Manifest{}, nil, fmt.Errorf("bundle needs manifest.json and embeddings.parquet")
	}
	var man Manifest
	if err := json.Unmarshal(manRaw, &man); err != nil {
		return Manifest{}, nil, fmt.Errorf("manifest: %w", err)
	}
	if sha256Hex(pq) != man.ContentSHA256 {
		return Manifest{}, nil, fmt.Errorf("parquet sha256 does not match manifest")
	}
	rows, err := readParquet(pq)
	if err != nil {
		return Manifest{}, nil, err
	}
	if err := checkRows(man, rows); err != nil {
		return Manifest{}, nil, err
	}
	return man, rows, nil
}

func loadBundle(ctx context.Context, store storage.Store, knowledgeID uuid.UUID, version string) (Manifest, []EmbeddingRow, error) {
	z, err := Zip(ctx, store, knowledgeID, version)
	if err != nil {
		return Manifest{}, nil, err
	}
	return OpenZip(z)
}

func loadRows(ctx context.Context, pool *pgxpool.Pool, knowledgeID uuid.UUID, model string) ([]EmbeddingRow, error) {
	rows, err := pool.Query(ctx, `
		SELECT kc.id::text, kc.ord, kc.content, ce.embedding
		FROM gratia.knowledge_chunks kc
		JOIN gratia.chunk_embeddings ce ON ce.chunk_id = kc.id
		WHERE kc.knowledge_id = $1 AND ce.embedding_model = $2
		ORDER BY kc.ord, kc.id`, knowledgeID, model)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []EmbeddingRow
	for rows.Next() {
		var row EmbeddingRow
		var emb pgvector.Vector
		if err := rows.Scan(&row.ChunkID, &row.Ord, &row.Content, &emb); err != nil {
			return nil, err
		}
		row.Embedding = append([]float32(nil), emb.Slice()...)
		if len(row.Embedding) == 0 {
			continue
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func existingDim(ctx context.Context, pool *pgxpool.Pool, knowledgeID uuid.UUID, model string) (int, error) {
	var dim int
	err := pool.QueryRow(ctx, `
		SELECT embedding_dim FROM gratia.chunk_embeddings
		WHERE knowledge_id = $1 AND embedding_model = $2
		LIMIT 1`, knowledgeID, model).Scan(&dim)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return dim, nil
}

func writeRows(ctx context.Context, pool *pgxpool.Pool, knowledgeID uuid.UUID, model string, rows []EmbeddingRow, keepIDs, ensure bool) error {
	ids := make([]uuid.UUID, len(rows))
	vecs := make([]pgvector.Vector, len(rows))
	used := map[int32]bool{}
	var next int32
	for i, row := range rows {
		id, err := uuid.Parse(row.ChunkID)
		if err != nil || !keepIDs {
			id = uuid.New()
		}
		ord := row.Ord
		if used[ord] {
			for used[next] {
				next++
			}
			ord = next
		}
		used[ord] = true
		if _, err := pool.Exec(ctx, `
			INSERT INTO gratia.knowledge_chunks (id, knowledge_id, ord, content, char_count)
			VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (id) DO UPDATE SET
				knowledge_id = EXCLUDED.knowledge_id,
				ord = EXCLUDED.ord,
				content = EXCLUDED.content,
				char_count = EXCLUDED.char_count`,
			id, knowledgeID, ord, row.Content, int32(len(row.Content))); err != nil {
			return fmt.Errorf("chunk: %w", err)
		}
		ids[i] = id
		vecs[i] = pgvector.NewVector(row.Embedding)
	}
	repo := vectorrepo.NewVectorRepo(pool)
	if err := repo.BulkUpsertEmbeddings(ctx, knowledgeID, ids, model, vecs); err != nil {
		return err
	}
	if !ensure {
		return nil
	}
	m, ef := hnswParams(ctx, pool)
	return vectorrepo.EnsureForKnowledge(ctx, pool, knowledgeID, m, ef)
}

func hnswParams(ctx context.Context, pool *pgxpool.Pool) (int, int) {
	var m, ef int32 = 16, 64
	_ = pool.QueryRow(ctx, `SELECT hnsw_m, hnsw_ef_construction FROM gratia.app_settings LIMIT 1`).Scan(&m, &ef)
	if m < 2 {
		m = 16
	}
	if ef < 4 {
		ef = 64
	}
	return int(m), int(ef)
}

func checkRows(m Manifest, rows []EmbeddingRow) error {
	if m.SchemaVersion != schemaVersion {
		return fmt.Errorf("unsupported snapshot schema %d", m.SchemaVersion)
	}
	if m.RowCount != len(rows) {
		return fmt.Errorf("manifest row_count %d != parquet %d", m.RowCount, len(rows))
	}
	for i, row := range rows {
		if len(row.Embedding) != m.EmbeddingDim {
			return fmt.Errorf("row %d dim %d != manifest %d", i, len(row.Embedding), m.EmbeddingDim)
		}
	}
	return nil
}

func find(ctx context.Context, store storage.Store, knowledgeID uuid.UUID, version string) (Snapshot, error) {
	idx, err := readIndex(ctx, store, knowledgeID)
	if err != nil {
		return Snapshot{}, err
	}
	for _, s := range idx.Snapshots {
		if s.Version == version {
			return s, nil
		}
	}
	return Snapshot{}, fmt.Errorf("snapshot %s not found", version)
}

func appendIndex(ctx context.Context, store storage.Store, knowledgeID uuid.UUID, snap Snapshot) error {
	idx, err := readIndex(ctx, store, knowledgeID)
	if err != nil {
		return err
	}
	idx.Snapshots = append([]Snapshot{snap}, idx.Snapshots...)
	return writeIndex(ctx, store, knowledgeID, idx)
}

func readIndex(ctx context.Context, store storage.Store, knowledgeID uuid.UUID) (indexFile, error) {
	var idx indexFile
	if store == nil || !store.Enabled() {
		return idx, fmt.Errorf("object storage disabled")
	}
	b, _, err := store.GetLimited(ctx, indexKey(knowledgeID), maxSnapshotBytes)
	if err != nil {
		if missingObject(err) {
			return idx, nil
		}
		return idx, err
	}
	if len(b) == 0 {
		return idx, nil
	}
	if err := json.Unmarshal(b, &idx); err != nil {
		return idx, fmt.Errorf("snapshot index: %w", err)
	}
	return idx, nil
}

func writeIndex(ctx context.Context, store storage.Store, knowledgeID uuid.UUID, idx indexFile) error {
	if idx.Snapshots == nil {
		idx.Snapshots = []Snapshot{}
	}
	raw, err := json.Marshal(idx)
	if err != nil {
		return err
	}
	return store.Put(ctx, indexKey(knowledgeID), "application/json", raw)
}

func missingObject(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, storage.ErrDisabled) {
		return true
	}
	s := err.Error()
	return strings.Contains(s, "NoSuchKey") || strings.Contains(s, "NotFound") || strings.Contains(s, "404")
}

func writeZip(zw *zip.Writer, name string, body []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(body)
	return err
}
