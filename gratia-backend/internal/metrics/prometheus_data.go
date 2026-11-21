package metrics

import (
	"context"
	"fmt"
	"io"
	"log"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"gratia/internal/db"
	"gratia/internal/storage"

	"github.com/jackc/pgx/v5/pgxpool"
)

// Data-plane Prometheus series for the Data Engineer dashboard.
// Heavy gauges (PG inventory, relation sizes, S3) are refreshed on a timer
// so /metrics stays cheap.

const (
	dataInventoryRefreshEvery = 60 * time.Second
	dataS3RefreshEvery        = 5 * time.Minute
	dataS3MaxObjects          = 20000
	dataRelationTopN          = 12
)

type dataInventorySnap struct {
	KnowledgeByStatus map[string]int64
	DocsByStatus      map[string]int64
	DatasourcesByKind map[string]int64
	DatasourcesByStat map[string]int64
	ChunksTotal       int64
	EmbeddingsTotal   int64
	Coverage          float64
	DBBytes           int64
	Relations         []relationSize
	CheckedAt         time.Time
}

type relationSize struct {
	Name  string
	Bytes int64
}

type s3Snap struct {
	Bucket     string
	Objects    int64
	Bytes      int64
	Truncated  bool
	CheckedAt  time.Time
	Err        string
	Configured bool
}

var (
	dataInvMu   sync.RWMutex
	dataInv     dataInventorySnap
	dataS3Mu    sync.RWMutex
	dataS3      s3Snap
	dataRefresh atomic.Bool

	ingestDocsOK      atomic.Uint64
	ingestDocsSkipped atomic.Uint64
	ingestDocsError   atomic.Uint64

	syncMu        sync.Mutex
	syncEnqueued  = map[string]uint64{}
	sftpAckOK     atomic.Uint64
	sftpAckFail   atomic.Uint64
	sftpArchived  atomic.Uint64
	syncTombstone = map[string]uint64{}

	probeMu      sync.Mutex
	probeOK      = map[string]uint64{}
	probeFail    = map[string]uint64{}
	probeLatSum  = map[string]float64{}
	probeLatCnt  = map[string]uint64{}
)

// StartDataMetricsRefresher periodically refreshes PG inventory + S3 size gauges.
// Safe to call once from API and worker boot.
func StartDataMetricsRefresher(ctx context.Context, pool *pgxpool.Pool) {
	if pool == nil || !dataRefresh.CompareAndSwap(false, true) {
		return
	}
	go func() {
		refreshDataInventory(ctx, pool)
		refreshDataS3(ctx)
		invTick := time.NewTicker(dataInventoryRefreshEvery)
		s3Tick := time.NewTicker(dataS3RefreshEvery)
		defer invTick.Stop()
		defer s3Tick.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-invTick.C:
				refreshDataInventory(ctx, pool)
			case <-s3Tick.C:
				refreshDataS3(ctx)
			}
		}
	}()
}

// IncIngestDocument records a finished document ingest attempt.
func IncIngestDocument(outcome string) {
	switch strings.ToLower(strings.TrimSpace(outcome)) {
	case "ok", "success", "ready":
		ingestDocsOK.Add(1)
	case "skipped", "skip":
		ingestDocsSkipped.Add(1)
	default:
		ingestDocsError.Add(1)
	}
}

// AddSyncResult records sync enqueue/tombstone totals by source_type.
func AddSyncResult(sourceType string, enqueued, tombstoned int) {
	src := normalizeLabel(sourceType, "unknown")
	syncMu.Lock()
	defer syncMu.Unlock()
	if enqueued > 0 {
		syncEnqueued[src] += uint64(enqueued)
	}
	if tombstoned > 0 {
		syncTombstone[src] += uint64(tombstoned)
	}
}

// AddSFTPAck records mirror-mode remote acknowledge outcomes.
func AddSFTPAck(ok bool) {
	if ok {
		sftpAckOK.Add(1)
	} else {
		sftpAckFail.Add(1)
	}
}

// AddSFTPArchive records Seaweed retention deletes for SFTP mirror collections.
func AddSFTPArchive(n int) {
	if n > 0 {
		sftpArchived.Add(uint64(n))
	}
}

// ObserveDatasourceProbe records probe outcomes by kind.
func ObserveDatasourceProbe(kind string, ok bool, d time.Duration) {
	k := normalizeLabel(kind, "unknown")
	probeMu.Lock()
	defer probeMu.Unlock()
	if ok {
		probeOK[k]++
	} else {
		probeFail[k]++
	}
	probeLatSum[k] += d.Seconds()
	probeLatCnt[k]++
}

// WriteDataPrometheus emits Data Engineer series.
func WriteDataPrometheus(w io.Writer) {
	dataInvMu.RLock()
	inv := dataInv
	dataInvMu.RUnlock()
	dataS3Mu.RLock()
	s3 := dataS3
	dataS3Mu.RUnlock()

	writeLabeledGauge(w, "gratia_knowledge_collections",
		"Knowledge collections by status", "status", inv.KnowledgeByStatus)
	writeLabeledGauge(w, "gratia_knowledge_documents",
		"Knowledge documents by status", "status", inv.DocsByStatus)
	writeLabeledGauge(w, "gratia_datasources",
		"Datasources by kind", "kind", inv.DatasourcesByKind)
	writeLabeledGauge(w, "gratia_datasources_status",
		"Datasources by status", "status", inv.DatasourcesByStat)

	fmt.Fprintf(w, "# HELP gratia_knowledge_chunks_total Total knowledge_chunks rows\n")
	fmt.Fprintf(w, "# TYPE gratia_knowledge_chunks_total gauge\n")
	fmt.Fprintf(w, "gratia_knowledge_chunks_total %d\n", inv.ChunksTotal)

	fmt.Fprintf(w, "# HELP gratia_knowledge_embeddings_total Total chunk_embeddings rows\n")
	fmt.Fprintf(w, "# TYPE gratia_knowledge_embeddings_total gauge\n")
	fmt.Fprintf(w, "gratia_knowledge_embeddings_total %d\n", inv.EmbeddingsTotal)

	fmt.Fprintf(w, "# HELP gratia_knowledge_embedding_coverage Embeddings/chunks ratio (0..1+)\n")
	fmt.Fprintf(w, "# TYPE gratia_knowledge_embedding_coverage gauge\n")
	fmt.Fprintf(w, "gratia_knowledge_embedding_coverage %.6f\n", inv.Coverage)

	fmt.Fprintf(w, "# HELP gratia_pg_database_bytes PostgreSQL database size in bytes\n")
	fmt.Fprintf(w, "# TYPE gratia_pg_database_bytes gauge\n")
	fmt.Fprintf(w, "gratia_pg_database_bytes %d\n", inv.DBBytes)

	fmt.Fprintf(w, "# HELP gratia_pg_relation_bytes Top relation sizes (bytes)\n")
	fmt.Fprintf(w, "# TYPE gratia_pg_relation_bytes gauge\n")
	for _, r := range inv.Relations {
		fmt.Fprintf(w, "gratia_pg_relation_bytes{relation=%q} %d\n", r.Name, r.Bytes)
	}

	if s3.Configured {
		fmt.Fprintf(w, "# HELP gratia_s3_objects Object count in default knowledge bucket (sampled)\n")
		fmt.Fprintf(w, "# TYPE gratia_s3_objects gauge\n")
		fmt.Fprintf(w, "gratia_s3_objects{bucket=%q} %d\n", s3.Bucket, s3.Objects)
		fmt.Fprintf(w, "# HELP gratia_s3_bytes Total object bytes in default knowledge bucket (sampled)\n")
		fmt.Fprintf(w, "# TYPE gratia_s3_bytes gauge\n")
		fmt.Fprintf(w, "gratia_s3_bytes{bucket=%q} %d\n", s3.Bucket, s3.Bytes)
		trunc := 0
		if s3.Truncated {
			trunc = 1
		}
		fmt.Fprintf(w, "# HELP gratia_s3_stats_truncated 1 if S3 sample hit max_objects\n")
		fmt.Fprintf(w, "# TYPE gratia_s3_stats_truncated gauge\n")
		fmt.Fprintf(w, "gratia_s3_stats_truncated{bucket=%q} %d\n", s3.Bucket, trunc)
	}

	fmt.Fprintf(w, "# HELP gratia_ingest_documents_total Document ingest outcomes\n")
	fmt.Fprintf(w, "# TYPE gratia_ingest_documents_total counter\n")
	fmt.Fprintf(w, "gratia_ingest_documents_total{outcome=\"ok\"} %d\n", ingestDocsOK.Load())
	fmt.Fprintf(w, "gratia_ingest_documents_total{outcome=\"skipped\"} %d\n", ingestDocsSkipped.Load())
	fmt.Fprintf(w, "gratia_ingest_documents_total{outcome=\"error\"} %d\n", ingestDocsError.Load())

	syncMu.Lock()
	enq := copyU64Map(syncEnqueued)
	tomb := copyU64Map(syncTombstone)
	syncMu.Unlock()
	fmt.Fprintf(w, "# HELP gratia_sync_enqueued_total Documents enqueued by knowledge sync source_type\n")
	fmt.Fprintf(w, "# TYPE gratia_sync_enqueued_total counter\n")
	for k, v := range enq {
		fmt.Fprintf(w, "gratia_sync_enqueued_total{source_type=%q} %d\n", k, v)
	}
	fmt.Fprintf(w, "# HELP gratia_sync_tombstoned_total Documents tombstoned by knowledge sync source_type\n")
	fmt.Fprintf(w, "# TYPE gratia_sync_tombstoned_total counter\n")
	for k, v := range tomb {
		fmt.Fprintf(w, "gratia_sync_tombstoned_total{source_type=%q} %d\n", k, v)
	}
	fmt.Fprintf(w, "# HELP gratia_sftp_ack_total SFTP mirror remote acknowledge outcomes\n")
	fmt.Fprintf(w, "# TYPE gratia_sftp_ack_total counter\n")
	fmt.Fprintf(w, "gratia_sftp_ack_total{result=\"ok\"} %d\n", sftpAckOK.Load())
	fmt.Fprintf(w, "gratia_sftp_ack_total{result=\"error\"} %d\n", sftpAckFail.Load())
	fmt.Fprintf(w, "# HELP gratia_sftp_archive_deleted_total SFTP mirror Seaweed retention deletes\n")
	fmt.Fprintf(w, "# TYPE gratia_sftp_archive_deleted_total counter\n")
	fmt.Fprintf(w, "gratia_sftp_archive_deleted_total %d\n", sftpArchived.Load())

	probeMu.Lock()
	okM := copyU64Map(probeOK)
	failM := copyU64Map(probeFail)
	latSum := copyF64Map(probeLatSum)
	latCnt := copyU64Map(probeLatCnt)
	probeMu.Unlock()
	fmt.Fprintf(w, "# HELP gratia_datasource_probes_total Datasource probe attempts by kind and result\n")
	fmt.Fprintf(w, "# TYPE gratia_datasource_probes_total counter\n")
	for k, v := range okM {
		fmt.Fprintf(w, "gratia_datasource_probes_total{kind=%q,result=\"ok\"} %d\n", k, v)
	}
	for k, v := range failM {
		fmt.Fprintf(w, "gratia_datasource_probes_total{kind=%q,result=\"error\"} %d\n", k, v)
	}
	fmt.Fprintf(w, "# HELP gratia_datasource_probe_duration_seconds_sum Cumulative probe latency by kind\n")
	fmt.Fprintf(w, "# TYPE gratia_datasource_probe_duration_seconds_sum counter\n")
	fmt.Fprintf(w, "# HELP gratia_datasource_probe_duration_seconds_count Probe latency samples by kind\n")
	fmt.Fprintf(w, "# TYPE gratia_datasource_probe_duration_seconds_count counter\n")
	for k, sum := range latSum {
		fmt.Fprintf(w, "gratia_datasource_probe_duration_seconds_sum{kind=%q} %.6f\n", k, sum)
		fmt.Fprintf(w, "gratia_datasource_probe_duration_seconds_count{kind=%q} %d\n", k, latCnt[k])
	}
}

func writeLabeledGauge(w io.Writer, name, help, label string, m map[string]int64) {
	fmt.Fprintf(w, "# HELP %s %s\n", name, help)
	fmt.Fprintf(w, "# TYPE %s gauge\n", name)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "%s{%s=%q} %d\n", name, label, k, m[k])
	}
}

func refreshDataInventory(ctx context.Context, pool *pgxpool.Pool) {
	cctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	q := db.New(pool)
	snap := dataInventorySnap{
		KnowledgeByStatus: map[string]int64{},
		DocsByStatus:      map[string]int64{},
		DatasourcesByKind: map[string]int64{},
		DatasourcesByStat: map[string]int64{},
		CheckedAt:         time.Now().UTC(),
	}
	if rows, err := q.CountKnowledgeByStatus(cctx); err == nil {
		for _, r := range rows {
			snap.KnowledgeByStatus[normalizeLabel(r.Status, "unknown")] = r.Count
		}
	} else {
		log.Printf("[metrics/data] knowledge by status: %v", err)
	}
	if rows, err := pool.Query(cctx, `
		SELECT COALESCE(status, 'unknown'), COUNT(*)::bigint
		FROM gratia.knowledge_documents GROUP BY 1`); err == nil {
		for rows.Next() {
			var st string
			var n int64
			if err := rows.Scan(&st, &n); err == nil {
				snap.DocsByStatus[normalizeLabel(st, "unknown")] = n
			}
		}
		rows.Close()
	}
	if rows, err := pool.Query(cctx, `
		SELECT COALESCE(kind, 'unknown'), COUNT(*)::bigint
		FROM gratia.datasources GROUP BY 1`); err == nil {
		for rows.Next() {
			var kind string
			var n int64
			if err := rows.Scan(&kind, &n); err == nil {
				snap.DatasourcesByKind[normalizeLabel(kind, "unknown")] = n
			}
		}
		rows.Close()
	}
	if rows, err := pool.Query(cctx, `
		SELECT COALESCE(status, 'unknown'), COUNT(*)::bigint
		FROM gratia.datasources GROUP BY 1`); err == nil {
		for rows.Next() {
			var st string
			var n int64
			if err := rows.Scan(&st, &n); err == nil {
				snap.DatasourcesByStat[normalizeLabel(st, "unknown")] = n
			}
		}
		rows.Close()
	}
	_ = pool.QueryRow(cctx, `SELECT COUNT(*)::bigint FROM gratia.knowledge_chunks`).Scan(&snap.ChunksTotal)
	_ = pool.QueryRow(cctx, `SELECT COUNT(*)::bigint FROM gratia.chunk_embeddings`).Scan(&snap.EmbeddingsTotal)
	if snap.ChunksTotal > 0 {
		snap.Coverage = float64(snap.EmbeddingsTotal) / float64(snap.ChunksTotal)
	}
	_ = pool.QueryRow(cctx, `SELECT pg_database_size(current_database())`).Scan(&snap.DBBytes)
	if rows, err := pool.Query(cctx, `
		SELECT n.nspname || '.' || c.relname AS rel,
		       pg_total_relation_size(c.oid)::bigint AS bytes
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'gratia' AND c.relkind IN ('r','m','p')
		ORDER BY bytes DESC
		LIMIT $1`, dataRelationTopN); err == nil {
		for rows.Next() {
			var name string
			var b int64
			if err := rows.Scan(&name, &b); err == nil {
				snap.Relations = append(snap.Relations, relationSize{Name: name, Bytes: b})
			}
		}
		rows.Close()
	}

	dataInvMu.Lock()
	dataInv = snap
	dataInvMu.Unlock()
}

func refreshDataS3(ctx context.Context) {
	store := storage.Default()
	cfg := storage.ConfigFromEnv()
	snap := s3Snap{Configured: store.Enabled() && cfg.Bucket != "", Bucket: cfg.Bucket, CheckedAt: time.Now().UTC()}
	if !snap.Configured {
		dataS3Mu.Lock()
		dataS3 = snap
		dataS3Mu.Unlock()
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	stats, err := storage.PrefixStats(cctx, store, cfg.Bucket, "", dataS3MaxObjects)
	if err != nil {
		snap.Err = err.Error()
		log.Printf("[metrics/data] s3 stats: %v", err)
	} else {
		snap.Objects = int64(stats.ObjectCount)
		snap.Bytes = stats.TotalBytes
		snap.Truncated = stats.Truncated
	}
	dataS3Mu.Lock()
	dataS3 = snap
	dataS3Mu.Unlock()
}

func normalizeLabel(s, fallback string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return fallback
	}
	s = strings.ReplaceAll(s, " ", "_")
	if len(s) > 64 {
		s = s[:64]
	}
	return s
}

func copyU64Map(in map[string]uint64) map[string]uint64 {
	out := make(map[string]uint64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func copyF64Map(in map[string]float64) map[string]float64 {
	out := make(map[string]float64, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// DataInventorySnapshotForTest exposes cached inventory for unit tests.
func DataInventorySnapshotForTest() dataInventorySnap {
	dataInvMu.RLock()
	defer dataInvMu.RUnlock()
	return dataInv
}

// ResetDataMetricsForTest clears counters (tests only).
func ResetDataMetricsForTest() {
	ingestDocsOK.Store(0)
	ingestDocsSkipped.Store(0)
	ingestDocsError.Store(0)
	syncMu.Lock()
	syncEnqueued = map[string]uint64{}
	syncTombstone = map[string]uint64{}
	syncMu.Unlock()
	probeMu.Lock()
	probeOK = map[string]uint64{}
	probeFail = map[string]uint64{}
	probeLatSum = map[string]float64{}
	probeLatCnt = map[string]uint64{}
	probeMu.Unlock()
}
