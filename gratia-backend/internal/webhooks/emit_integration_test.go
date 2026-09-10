//go:build integration

package webhooks_test

import (
	"context"
	"os"
	"testing"

	"gratia/internal/db"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func TestEmitCreatesOutboundDelivery(t *testing.T) {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Skip("DATABASE_URL not set")
	}
	pool, err := pgxpool.New(context.Background(), dsn)
	require.NoError(t, err)
	t.Cleanup(pool.Close)

	q := db.New(pool)
	sec, err := webhooks.GenerateSecret()
	require.NoError(t, err)

	sub, err := q.CreateWebhookSubscription(context.Background(), db.CreateWebhookSubscriptionParams{
		Name:         "emit-test-" + uuid.New().String()[:8],
		Description:  "",
		TargetURL:    "https://example.com/hooks/gratia",
		SecretHash:   sec.Hash,
		SecretEnc:    sec.Enc,
		SecretPrefix: sec.Prefix,
		Events:       []string{webhooks.EventWebhookTest},
		Filters:      []byte("{}"),
		Enabled:      true,
		MaxAttempts:  3,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = q.DeleteWebhookSubscription(context.Background(), sub.ID) })

	runID := uuid.New().String()
	require.NoError(t, webhooks.Emit(context.Background(), q, webhooks.PlatformEvent{
		Type: webhooks.EventWebhookTest,
		ID:   runID,
		Data: map[string]any{"ping": true},
	}))

	rows, err := q.ListWebhookOutboundDeliveriesBySubscription(context.Background(), db.ListWebhookOutboundDeliveriesBySubscriptionParams{
		SubscriptionID: sub.ID,
		Limit:          10,
		Offset:         0,
	})
	require.NoError(t, err)
	require.Len(t, rows, 1)
	require.Equal(t, runID, rows[0].EventID)
	require.Equal(t, "pending", rows[0].Status)
}
