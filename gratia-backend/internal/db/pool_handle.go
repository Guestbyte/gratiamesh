package db

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// ErrUnavailable is returned by PoolHandle when the process-wide pool is nil
// (database not connected yet, or dropped after a disconnect).
var ErrUnavailable = errors.New("database unavailable")

// PoolHandle returns a DBTX that always delegates to the current Pool.
// Use this instead of passing Pool into db.New at boot so queries keep
// working after a late Connect() / reconnect.
func PoolHandle() DBTX {
	return poolHandle{}
}

type poolHandle struct{}

func (poolHandle) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	p := Pool
	if p == nil {
		return pgconn.CommandTag{}, ErrUnavailable
	}
	return p.Exec(ctx, sql, args...)
}

func (poolHandle) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	p := Pool
	if p == nil {
		return nil, ErrUnavailable
	}
	return p.Query(ctx, sql, args...)
}

func (poolHandle) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	p := Pool
	if p == nil {
		return errRow{err: ErrUnavailable}
	}
	return p.QueryRow(ctx, sql, args...)
}

type errRow struct{ err error }

func (r errRow) Scan(dest ...any) error { return r.err }

// Available reports whether the pool exists and accepts a ping.
func Available(ctx context.Context) bool {
	p := Pool
	if p == nil {
		return false
	}
	return p.Ping(ctx) == nil
}
