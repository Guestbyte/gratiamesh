package db_test

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
)

func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		url = "postgres://gratiamesh:gratiamesh@localhost:5432/gratiamesh?sslmode=disable&search_path=gratia,public"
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

// TestUUIDV7Defaults verifies PLAN_POSTGRES_18 fase C: append-heavy tables
// default new PKs to uuidv7() (version nibble 7).
func TestUUIDV7Defaults(t *testing.T) {
	pool := testPool(t)
	ctx := context.Background()

	tables := []string{
		"gratia.chat_messages",
		"gratia.usage_log",
		"gratia.knowledge_chunks",
		"gratia.audit_events",
		"gratia.tool_invocations",
	}
	for _, table := range tables {
		var def string
		err := pool.QueryRow(ctx,
			`SELECT pg_get_expr(adbin, adrelid)
			 FROM pg_attrdef d
			 JOIN pg_attribute a ON a.attrelid = d.adrelid AND a.attnum = d.adnum
			 WHERE a.attrelid = $1::regclass AND a.attname = 'id'`,
			table,
		).Scan(&def)
		require.NoError(t, err, table)
		require.Contains(t, def, "uuidv7", table+": default="+def)
	}

	var id uuid.UUID
	err := pool.QueryRow(ctx, `SELECT uuidv7()`).Scan(&id)
	require.NoError(t, err)
	require.Equal(t, uuid.Version(7), id.Version())
}
