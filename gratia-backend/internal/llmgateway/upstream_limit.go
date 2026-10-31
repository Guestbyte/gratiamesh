package llmgateway

import (
	"context"
	"sync"
	"time"

	"golang.org/x/sync/semaphore"

	"gratia/internal/db"
)

const embedMaxConcurrentDefault int64 = 2

const (
	maxConcurrentUpstreamMin int32 = 1
	maxConcurrentUpstreamMax int32 = 10000
	upstreamLimitDefault     int32 = 200
)

func clampConcurrentUpstream(n int32) int32 {
	if n < maxConcurrentUpstreamMin {
		return maxConcurrentUpstreamMin
	}
	if n > maxConcurrentUpstreamMax {
		return maxConcurrentUpstreamMax
	}
	return n
}

var (
	upstreamLimitMu     sync.Mutex
	upstreamSem         *semaphore.Weighted
	upstreamSemMax      int64
	upstreamLimitLoaded time.Time
	upstreamLimitTTL    = 5 * time.Second
)

func maxConcurrentUpstream(ctx context.Context) int64 {
	if db.Pool == nil {
		return int64(upstreamLimitDefault)
	}
	var n int32
	if err := db.Pool.QueryRow(ctx, `SELECT max_concurrent_upstream FROM gratia.app_settings LIMIT 1`).Scan(&n); err != nil {
		return int64(upstreamLimitDefault)
	}
	n = clampConcurrentUpstream(n)
	if n <= 0 {
		return int64(upstreamLimitDefault)
	}
	return int64(n)
}

func upstreamWeighted(ctx context.Context) *semaphore.Weighted {
	upstreamLimitMu.Lock()
	defer upstreamLimitMu.Unlock()
	if upstreamSem == nil || time.Since(upstreamLimitLoaded) >= upstreamLimitTTL {
		upstreamLimitLoaded = time.Now()
		max := maxConcurrentUpstream(ctx)
		if max < 1 {
			max = 1
		}
		if upstreamSem == nil || upstreamSemMax != max {
			upstreamSem = semaphore.NewWeighted(max)
			upstreamSemMax = max
		}
	}
	return upstreamSem
}

// AcquireUpstream limits concurrent outbound LLM HTTP (chat, embeddings, gateway admin).
func AcquireUpstream(ctx context.Context) error {
	return upstreamWeighted(ctx).Acquire(ctx, 1)
}

// ReleaseUpstream releases a slot from AcquireUpstream.
func ReleaseUpstream() {
	upstreamLimitMu.Lock()
	sem := upstreamSem
	upstreamLimitMu.Unlock()
	if sem != nil {
		sem.Release(1)
	}
}

// EmbedParallelLimit returns parallel embedding batch workers from app settings.
func EmbedParallelLimit(ctx context.Context) int64 {
	max := maxConcurrentUpstream(ctx)
	if max < 1 {
		return 1
	}
	if max > embedMaxConcurrentDefault {
		return max
	}
	return embedMaxConcurrentDefault
}
