package appsettings

import (
	"context"
	"os"
	"strconv"

	"gratia/internal/db"
)

// S3 sync limit bounds for validation and clamping.
const (
	S3MaxObjectsMin       int32 = 0
	S3MaxObjectsMax       int32 = 1_000_000
	S3MaxEnqueueMin       int32 = 1
	S3MaxEnqueueMax       int32 = 100_000
	S3EnqueueBatchMin     int32 = 1
	S3EnqueueBatchMax     int32 = 1000
	S3MaxPendingMin       int32 = 1
	S3MaxPendingMax       int32 = 10_000
	DefaultS3MaxObjects   int32 = 0
	DefaultS3MaxEnqueue   int32 = 5000
	DefaultS3EnqueueBatch int32 = 100
	DefaultS3MaxPending   int32 = 500
)

// S3SyncLimits holds resolved operational caps for knowledge S3 sync.
type S3SyncLimits struct {
	MaxObjects   int
	MaxEnqueue   int
	EnqueueBatch int
	MaxPending   int64
}

// ResolveKnowledgeSyncLimits reads app_settings with env fallbacks.
// Shared by S3, Git, Drive, Web, Microsoft 365, Azure Blob, and SFTP sync.
func ResolveKnowledgeSyncLimits(ctx context.Context, q *db.Queries) (S3SyncLimits, error) {
	row, err := q.GetAppSettings(ctx)
	if err != nil {
		return envS3SyncLimits(), err
	}
	lim := S3SyncLimits{
		MaxObjects:   int(row.KnowledgeS3MaxObjects),
		MaxEnqueue:   int(row.KnowledgeS3MaxEnqueue),
		EnqueueBatch: int(row.KnowledgeS3EnqueueBatch),
		MaxPending:   int64(row.KnowledgeIngestMaxPending),
	}
	if lim.MaxEnqueue <= 0 {
		lim.MaxEnqueue = int(DefaultS3MaxEnqueue)
	}
	if lim.EnqueueBatch <= 0 {
		lim.EnqueueBatch = int(DefaultS3EnqueueBatch)
	}
	if lim.MaxPending <= 0 {
		lim.MaxPending = int64(DefaultS3MaxPending)
	}
	return lim, nil
}

// ResolveS3SyncLimits is the historical name for ResolveKnowledgeSyncLimits.
func ResolveS3SyncLimits(ctx context.Context, q *db.Queries) (S3SyncLimits, error) {
	return ResolveKnowledgeSyncLimits(ctx, q)
}

func envS3SyncLimits() S3SyncLimits {
	return S3SyncLimits{
		MaxObjects:   envInt("KNOWLEDGE_S3_MAX_OBJECTS", int(DefaultS3MaxObjects)),
		MaxEnqueue:   envInt("KNOWLEDGE_S3_MAX_ENQUEUE", int(DefaultS3MaxEnqueue)),
		EnqueueBatch: envInt("KNOWLEDGE_S3_ENQUEUE_BATCH", int(DefaultS3EnqueueBatch)),
		MaxPending:   int64(envInt("KNOWLEDGE_INGEST_MAX_PENDING_GLOBAL", int(DefaultS3MaxPending))),
	}
}

func envInt(key string, def int) int {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return def
	}
	return n
}

// ClampS3SyncLimitsFields clamps patch values onto row defaults.
func ClampS3SyncLimitsFields(
	maxObjects, maxEnqueue, enqueueBatch, maxPending *int32,
	row db.GratiaAppSetting,
) (int32, int32, int32, int32) {
	mo := row.KnowledgeS3MaxObjects
	me := row.KnowledgeS3MaxEnqueue
	eb := row.KnowledgeS3EnqueueBatch
	mp := row.KnowledgeIngestMaxPending
	if maxObjects != nil {
		mo = ClampInt32(*maxObjects, S3MaxObjectsMin, S3MaxObjectsMax)
	}
	if maxEnqueue != nil {
		me = ClampInt32(*maxEnqueue, S3MaxEnqueueMin, S3MaxEnqueueMax)
	}
	if enqueueBatch != nil {
		eb = ClampInt32(*enqueueBatch, S3EnqueueBatchMin, S3EnqueueBatchMax)
	}
	if maxPending != nil {
		mp = ClampInt32(*maxPending, S3MaxPendingMin, S3MaxPendingMax)
	}
	return mo, me, eb, mp
}
