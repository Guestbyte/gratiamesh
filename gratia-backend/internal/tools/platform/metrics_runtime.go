package platform

import (
	"context"
	"encoding/json"
	"os"
	"runtime"
	"strings"
	"time"

	"gratia/internal/db"
)

var processStart = time.Now()

func init() {
	register("metrics.runtime_snapshot", actionRuntimeSnapshot)
}

func actionRuntimeSnapshot(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)

	out := map[string]any{
		"checked_at":              time.Now().UTC().Format(time.RFC3339),
		"uptime_seconds":          int64(time.Since(processStart).Seconds()),
		"goroutines":              runtime.NumGoroutine(),
		"memory_alloc_bytes":      mem.Alloc,
		"heap_inuse_bytes":        mem.HeapInuse,
		"heap_sys_bytes":          mem.HeapSys,
		"gc_cycles_total":         mem.NumGC,
		"grafana_url":               strings.TrimSpace(os.Getenv("GRATIA_GRAFANA_PUBLIC_URL")),
		"prometheus_configured":     strings.TrimSpace(os.Getenv("GRATIA_PROMETHEUS_URL")) != "",
		"official_dashboards":       []string{"overview", "ciso", "finops", "education", "data-engineer", "agent"},
		"official_dashboards_hint":  "Grafana folder Official: Overview, Security & Audit (ciso), FinOps, Education, Data Engineer, Agent(+PublicOps)",
	}

	dbpool := map[string]any{"connected": false}
	if db.Pool != nil {
		s := db.Pool.Stat()
		acquired := s.AcquiredConns()
		max := s.MaxConns()
		util := 0.0
		if max > 0 {
			util = float64(acquired) / float64(max)
		}
		dbpool = map[string]any{
			"connected":               true,
			"total_conns":             s.TotalConns(),
			"idle_conns":              s.IdleConns(),
			"acquired_conns":          acquired,
			"max_conns":               max,
			"acquired_ratio":          util,
			"acquire_count_total":     s.AcquireCount(),
			"empty_acquire_total":     s.EmptyAcquireCount(),
			"canceled_acquire_total":  s.CanceledAcquireCount(),
			"acquire_seconds_total":   s.AcquireDuration().Seconds(),
			"new_conns_total":         s.NewConnsCount(),
			"max_lifetime_destroy":    s.MaxLifetimeDestroyCount(),
			"max_idle_destroy":        s.MaxIdleDestroyCount(),
		}
	}
	out["dbpool"] = dbpool

	jobs := map[string]any{}
	if queries != nil {
		if c, err := queries.CountBackgroundJobsByStatus(ctx, "pending"); err == nil {
			jobs["pending"] = c
		}
		if c, err := queries.CountBackgroundJobsByStatus(ctx, "running"); err == nil {
			jobs["running"] = c
		}
		if c, err := queries.CountBackgroundJobsByStatus(ctx, "failed"); err == nil {
			jobs["failed"] = c
		}
	}
	out["jobs"] = jobs
	out["hints"] = runtimeHints(dbpool, jobs, runtime.NumGoroutine(), mem.Alloc)

	return encodeJSON(out)
}

func runtimeHints(dbpool, jobs map[string]any, goroutines int, alloc uint64) []string {
	hints := []string{}
	connected, _ := dbpool["connected"].(bool)
	if !connected {
		hints = append(hints, "DB pool not connected in this process — cannot assess acquire pressure here.")
		return hints
	}
	acquired, _ := dbpool["acquired_conns"].(int32)
	max, _ := dbpool["max_conns"].(int32)
	idle, _ := dbpool["idle_conns"].(int32)
	total, _ := dbpool["total_conns"].(int32)
	ratio, _ := dbpool["acquired_ratio"].(float64)

	switch {
	case max > 0 && ratio >= 0.9:
		hints = append(hints, "DB pool near saturation (acquired≈max). Check empty_acquire via gm_prometheus_query preset=dbpool_pressure; consider raising GRATIA_DB_POOL_MAX_CONNS or adding replicas carefully vs Postgres max_connections.")
	case max > 0 && ratio >= 0.7:
		hints = append(hints, "DB pool utilization elevated (≥70%). Watch acquired vs max under load; prefer gm_prometheus_query preset=dbpool_pressure.")
	case total > 0 && idle >= total-1 && acquired <= 1:
		hints = append(hints, "DB pool looks healthy/idle (total≈idle, acquired low). High idle alone is not a bottleneck and does not justify PgBouncer.")
	default:
		hints = append(hints, "DB pool within normal band for this snapshot. Correlate with Prometheus if diagnosing a past spike.")
	}

	if pending, ok := jobs["pending"].(int64); ok && pending >= 50 {
		hints = append(hints, "Background jobs pending is high — worker may be saturated.")
	} else if pending, ok := jobs["pending"].(int64); ok && pending >= 10 {
		hints = append(hints, "Background jobs pending elevated — watch queue depth.")
	}
	if failed, ok := jobs["failed"].(int64); ok && failed > 0 {
		hints = append(hints, "There are failed background jobs — use gm_list_jobs status=failed.")
	}
	if goroutines >= 2000 {
		hints = append(hints, "Goroutine count critically high — possible leak or SSE fan-out issue.")
	} else if goroutines >= 500 {
		hints = append(hints, "Goroutine count elevated — investigate long-lived streams or leaks.")
	}
	if alloc >= 512<<20 {
		hints = append(hints, "Memory alloc ≥512MiB — watch heap trend in Grafana Overview.")
	} else if alloc >= 256<<20 {
		hints = append(hints, "Memory alloc ≥256MiB — acceptable under eval load; watch for sustained growth.")
	}
	return hints
}
