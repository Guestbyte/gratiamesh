package db

import (
	"context"
	"fmt"
	"os"
	"runtime"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	pgxvector "github.com/pgvector/pgvector-go/pgx"
)

var Pool *pgxpool.Pool

// Connect parses DATABASE_URL, applies the pool tunables driven by env
// vars (with sensible defaults for a 1-replica dev environment) and
// registers the pgvector codec on every new connection.
//
// All knobs are opt-in: when the env var is unset, the default is
// applied. The defaults are documented in docs/OPERATIONS.md §DB pool.
//
// Env vars:
//
//	GRATIA_DB_POOL_MAX_CONNS         default runtime.NumCPU() * 4
//	GRATIA_DB_POOL_MIN_CONNS         default 2
//	GRATIA_DB_POOL_MAX_CONN_LIFETIME default 30m
//	GRATIA_DB_POOL_MAX_CONN_IDLE     default 5m
//	GRATIA_DB_POOL_HEALTHCHECK       default 30s
//	GRATIA_DB_POOL_LIFETIME_JITTER   default 20% of MaxConnLifetime
func Connect() error {
	if Pool != nil {
		return nil
	}

	url := DatabaseURL()

	config, err := pgxpool.ParseConfig(url)
	if err != nil {
		return fmt.Errorf("parse pgxpool config: %w", err)
	}

	config.MaxConns = int32(envInt("GRATIA_DB_POOL_MAX_CONNS", runtime.NumCPU()*4))
	config.MinConns = int32(envInt("GRATIA_DB_POOL_MIN_CONNS", 2))
	config.MaxConnLifetime = envDuration("GRATIA_DB_POOL_MAX_CONN_LIFETIME", 30*time.Minute)
	config.MaxConnIdleTime = envDuration("GRATIA_DB_POOL_MAX_CONN_IDLE", 5*time.Minute)
	config.HealthCheckPeriod = envDuration("GRATIA_DB_POOL_HEALTHCHECK", 30*time.Second)
	config.MaxConnLifetimeJitter = time.Duration(float64(config.MaxConnLifetime) * 0.2)

	// MinConns must not exceed MaxConns (pgx validates this internally
	// and panics). Guard for misconfiguration via env vars.
	if config.MinConns > config.MaxConns {
		config.MinConns = config.MaxConns
	}

	config.AfterConnect = func(ctx context.Context, conn *pgx.Conn) error {
		var oid uint32
		if err := conn.QueryRow(ctx, "SELECT oid FROM pg_type WHERE typname = 'vector'").Scan(&oid); err != nil {
			return fmt.Errorf("get vector type oid: %w", err)
		}
		conn.TypeMap().RegisterType(&pgtype.Type{
			Name:  "vector",
			OID:   oid,
			Codec: pgxvector.VectorCodec{},
		})
		return nil
	}

	pool, err := pgxpool.NewWithConfig(context.Background(), config)
	if err != nil {
		return fmt.Errorf("create pgxpool: %w", err)
	}

	Pool = pool
	return nil
}

func Close() {
	if Pool != nil {
		Pool.Close()
		Pool = nil
	}
}

// envInt returns the integer value of an env var, or fallback if unset /
// unparseable. A negative value falls back too.
func envInt(name string, fallback int) int {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

// envDuration returns the time.Duration value of an env var, or fallback
// if unset / unparseable. Accepts any string parseable by time.ParseDuration
// (e.g. "30m", "1h", "45s").
func envDuration(name string, fallback time.Duration) time.Duration {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	d, err := time.ParseDuration(v)
	if err != nil || d < 0 {
		return fallback
	}
	return d
}
