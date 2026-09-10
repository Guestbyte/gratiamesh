package metrics

import (
	"fmt"
	"io"

	"github.com/jackc/pgx/v5/pgxpool"
)

// WriteDBPoolPrometheus emits pgxpool.Stat() counters and gauges to the
// Prometheus text format. It is a no-op when pool is nil (e.g. the
// metrics endpoint is hit before Connect).
//
// Exposed metrics:
//
//	gratia_dbpool_total_conns          gauge   total connections in the pool
//	gratia_dbpool_idle_conns           gauge   connections currently idle
//	gratia_dbpool_acquired_conns       gauge   connections currently in use
//	gratia_dbpool_max_conns            gauge   configured max
//	gratia_dbpool_acquire_count_total  counter pool.Acquire calls
//	gratia_dbpool_empty_acquire_total  counter pool.Acquire that had to wait
//	gratia_dbpool_canceled_total       counter acquires canceled by the caller
//	gratia_dbpool_acquire_seconds_total counter  cumulative wait time
//	gratia_dbpool_new_conns_total      counter pool.NewConn calls
//	gratia_dbpool_max_lifetime_destroy_total counter conns destroyed by lifetime
//	gratia_dbpool_max_idle_destroy_total     counter conns destroyed by idleness
func WriteDBPoolPrometheus(w io.Writer, pool *pgxpool.Pool) {
	if pool == nil {
		return
	}
	s := pool.Stat()

	gauge := func(name, help string, v float64) {
		fmt.Fprintf(w, "# HELP %s %s\n", name, help)
		fmt.Fprintf(w, "# TYPE %s gauge\n", name)
		fmt.Fprintf(w, "%s %g\n", name, v)
	}
	counter := func(name, help string, v float64) {
		fmt.Fprintf(w, "# HELP %s %s\n", name, help)
		fmt.Fprintf(w, "# TYPE %s counter\n", name)
		fmt.Fprintf(w, "%s %g\n", name, v)
	}

	gauge("gratia_dbpool_total_conns",
		"Total connections currently in the pool", float64(s.TotalConns()))
	gauge("gratia_dbpool_idle_conns",
		"Connections currently idle", float64(s.IdleConns()))
	gauge("gratia_dbpool_acquired_conns",
		"Connections currently checked out",
		float64(s.AcquiredConns()))
	gauge("gratia_dbpool_max_conns",
		"Configured max connections", float64(s.MaxConns()))

	counter("gratia_dbpool_acquire_count_total",
		"Total pool.Acquire calls (success or wait)", float64(s.AcquireCount()))
	counter("gratia_dbpool_empty_acquire_total",
		"Acquires that had to wait for a free connection",
		float64(s.EmptyAcquireCount()))
	counter("gratia_dbpool_canceled_acquire_total",
		"Acquires canceled by the caller", float64(s.CanceledAcquireCount()))
	counter("gratia_dbpool_acquire_seconds_total",
		"Cumulative seconds spent waiting for an Acquire",
		s.AcquireDuration().Seconds())
	counter("gratia_dbpool_new_conns_total",
		"Total new connections created by the pool",
		float64(s.NewConnsCount()))
	counter("gratia_dbpool_max_lifetime_destroy_total",
		"Connections destroyed because they exceeded MaxConnLifetime",
		float64(s.MaxLifetimeDestroyCount()))
	counter("gratia_dbpool_max_idle_destroy_total",
		"Connections destroyed because they exceeded MaxConnIdleTime",
		float64(s.MaxIdleDestroyCount()))
}
