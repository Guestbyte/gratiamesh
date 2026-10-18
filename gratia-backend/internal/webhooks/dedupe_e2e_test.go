package webhooks_test

import (
	"context"
	"os"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/jobqueue"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func webhookE2EPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia"
	}
	pool, err := pgxpool.New(context.Background(), url)
	if err != nil {
		t.Skipf("postgres not available: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("postgres not reachable: %v", err)
	}
	t.Cleanup(func() { pool.Close() })
	return pool
}

// TestEmitWebhookDedupe_doubleEnqueueIsNoOp is an end-to-end check of the
// business case that motivated dedupe: emitting the same outbound delivery
// twice must leave a single pending/running WebhookDeliveryJob.
func TestEmitWebhookDedupe_doubleEnqueueIsNoOp(t *testing.T) {
	pool := webhookE2EPool(t)
	q := db.New(pool)
	ctx := context.Background()

	if os.Getenv("JWT_SECRET") == "" && os.Getenv("WEBHOOK_SECRET_KEY") == "" {
		t.Setenv("JWT_SECRET", "e2e-dedupe-test-secret-key-32bytes!!")
	}
	sec, err := webhooks.GenerateSecret()
	require.NoError(t, err)

	sub, err := q.CreateWebhookSubscription(ctx, db.CreateWebhookSubscriptionParams{
		Name:         "e2e-dedupe-" + uuid.New().String()[:8],
		Description:  "",
		TargetURL:    "http://127.0.0.1:9/never",
		SecretHash:   sec.Hash,
		SecretEnc:    sec.Enc,
		SecretPrefix: sec.Prefix,
		Events:       []string{webhooks.EventAgentRunCompleted},
		Filters:      []byte("{}"),
		Enabled:      true,
		MaxAttempts:  3,
	})
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE kind = $1 AND args->>'delivery_id' IN (
			SELECT id::text FROM gratia.webhook_outbound_deliveries WHERE subscription_id = $2)`,
			jobqueue.KindWebhookDelivery, sub.ID)
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.webhook_outbound_deliveries WHERE subscription_id = $1`, sub.ID)
		_ = q.DeleteWebhookSubscription(ctx, sub.ID)
	})

	eventID := "e2e-dedupe-" + uuid.New().String()
	require.NoError(t, webhooks.Emit(ctx, q, webhooks.PlatformEvent{
		Type: webhooks.EventAgentRunCompleted,
		ID:   eventID,
		Data: map[string]any{"run_id": uuid.New().String(), "ping": true},
	}))

	var deliveryID uuid.UUID
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT id FROM gratia.webhook_outbound_deliveries
		WHERE subscription_id = $1 AND event_id = $2
		ORDER BY created_at DESC LIMIT 1`, sub.ID, eventID).Scan(&deliveryID))
	require.NotEqual(t, uuid.Nil, deliveryID)

	dedupeKey := "webhook:" + deliveryID.String()

	// Simulate admin retry while the first job is still pending/running:
	// a second enqueue with the same key must be a no-op.
	second, err := jobqueue.EnqueueReturningWithOpts(ctx, q, jobqueue.KindWebhookDelivery,
		map[string]uuid.UUID{"delivery_id": deliveryID}, 3,
		jobqueue.EnqueueOpts{
			At:        time.Now().Add(1 * time.Hour), // keep out of the live runner
			DedupeKey: dedupeKey,
		})
	require.NoError(t, err)
	require.Zero(t, second.ID, "second enqueue with same delivery_id must be a no-op")

	var n int64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM gratia.background_jobs
		WHERE kind = $1 AND dedupe_key = $2 AND status IN ('pending','running')`,
		jobqueue.KindWebhookDelivery, dedupeKey).Scan(&n))
	require.Equal(t, int64(1), n, "exactly one WebhookDeliveryJob for the delivery")

	// Pin the first job to future so the live runner does not race cleanup.
	_, _ = pool.Exec(ctx, `
		UPDATE gratia.background_jobs
		SET scheduled_at = now() + interval '1 hour'
		WHERE dedupe_key = $1 AND status = 'pending'`, dedupeKey)
}

// TestWebhookRetryWhileRunning_dedupe covers the admin retry path while a
// delivery job is marked running (the real duplication scenario).
func TestWebhookRetryWhileRunning_dedupe(t *testing.T) {
	pool := webhookE2EPool(t)
	q := db.New(pool)
	ctx := context.Background()

	deliveryID := uuid.New()
	key := "webhook:" + deliveryID.String()
	future := time.Now().Add(2 * time.Hour)

	first, err := jobqueue.EnqueueReturningWithOpts(ctx, q, jobqueue.KindWebhookDelivery,
		map[string]uuid.UUID{"delivery_id": deliveryID}, 3,
		jobqueue.EnqueueOpts{At: future, DedupeKey: key})
	require.NoError(t, err)
	require.NotZero(t, first.ID)
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM gratia.background_jobs WHERE id = $1`, first.ID)
	})

	// Simulate claim: mark running under a fake worker.
	_, err = pool.Exec(ctx, `
		UPDATE gratia.background_jobs
		SET status = 'running', worker_id = 'e2e-test', heartbeat_at = now(), started_at = now()
		WHERE id = $1`, first.ID)
	require.NoError(t, err)

	retry, err := jobqueue.EnqueueReturningWithOpts(ctx, q, jobqueue.KindWebhookDelivery,
		map[string]uuid.UUID{"delivery_id": deliveryID}, 3,
		jobqueue.EnqueueOpts{At: future, DedupeKey: key})
	require.NoError(t, err)
	require.Zero(t, retry.ID, "retry while running must not create a second job")

	var n int64
	require.NoError(t, pool.QueryRow(ctx, `
		SELECT COUNT(*) FROM gratia.background_jobs
		WHERE dedupe_key = $1 AND status IN ('pending','running')`, key).Scan(&n))
	require.Equal(t, int64(1), n)
}
