package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	sqlQueriesTotal = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gratia_sql_queries_total",
		Help: "SQL agent tool queries by mode and outcome",
	}, []string{"mode", "result"})
	sqlQueryDuration = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gratia_sql_query_duration_seconds",
		Help:    "SQL agent tool execution latency in seconds",
		Buckets: []float64{0.01, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"mode"})
	sqlRowsReturned = promauto.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "gratia_sql_rows_returned",
		Help:    "Number of rows returned by SQL agent tool queries",
		Buckets: []float64{0, 1, 5, 10, 25, 50, 100, 250, 500, 1000},
	}, []string{"mode"})
	sqlRateLimited = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gratia_sql_rate_limited_total",
		Help: "SQL agent tool calls rejected by rate or concurrency limits",
	}, []string{"scope"})
	sqlTruncated = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gratia_sql_truncated_total",
		Help: "SQL agent tool results truncated by row, byte, or cell cap",
	}, []string{"mode", "reason"})
)

func IncSQLQuery(mode, result string) {
	sqlQueriesTotal.WithLabelValues(mode, result).Inc()
}

func ObserveSQLQueryDuration(mode string, seconds float64) {
	sqlQueryDuration.WithLabelValues(mode).Observe(seconds)
}

func ObserveSQLRowsReturned(mode string, rows int) {
	sqlRowsReturned.WithLabelValues(mode).Observe(float64(rows))
}

func IncSQLRateLimited(scope string) {
	sqlRateLimited.WithLabelValues(scope).Inc()
}

func IncSQLTruncated(mode, reason string) {
	sqlTruncated.WithLabelValues(mode, reason).Inc()
}
