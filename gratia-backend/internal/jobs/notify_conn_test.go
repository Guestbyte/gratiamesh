package jobs

import (
	"context"
	"os"
	"testing"
	"time"

	"gratia/internal/db"
	"gratia/internal/jobqueue"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func testNotifyPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = db.DatabaseURL()
	}
	cfg, err := pgxpool.ParseConfig(url)
	require.NoError(t, err)
	cfg.MaxConns = 1
	cfg.MinConns = 0
	pool, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Skipf("postgres not available: %v", err)
	}
	if err := pool.Ping(context.Background()); err != nil {
		pool.Close()
		t.Skipf("postgres not reachable: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func TestOpenNotifyConn_DoesNotOccupyPoolSlot(t *testing.T) {
	pool := testNotifyPool(t)
	prev := db.Pool
	db.Pool = pool
	t.Cleanup(func() { db.Pool = prev })

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	conn, err := openNotifyConn(ctx)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close(context.Background()) })

	qctx, qcancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer qcancel()
	var one int
	require.NoError(t, pool.QueryRow(qctx, `SELECT 1`).Scan(&one),
		"pool MaxConns=1 must stay usable while LISTEN uses a dedicated conn")
	require.Equal(t, 1, one)
}

func TestListenNotifyLoop_WakesOnNotify(t *testing.T) {
	_ = testNotifyPool(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	conn, err := openNotifyConn(ctx)
	require.NoError(t, err)

	woke := make(chan struct{}, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = listenNotifyLoop(ctx, conn, func() {
			select {
			case woke <- struct{}{}:
			default:
			}
		})
	}()

	notifyPool := testNotifyPool(t)
	_, err = notifyPool.Exec(context.Background(), `SELECT pg_notify($1, 'test')`, jobqueue.NotifyChannel)
	require.NoError(t, err)

	select {
	case <-woke:
	case <-time.After(3 * time.Second):
		t.Fatal("timeout waiting for LISTEN notification")
	}

	// Cancel first so WaitForNotification returns before Close (avoids pgx race).
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("timeout waiting for listenNotifyLoop exit")
	}
	require.NoError(t, conn.Close(context.Background()))
}
