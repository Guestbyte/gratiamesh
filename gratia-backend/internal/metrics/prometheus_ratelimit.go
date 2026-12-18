package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var httpRateLimited = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "gratia_http_rate_limited_total",
	Help: "HTTP requests rejected with 429 by the API rate limiter.",
}, []string{"bucket"})

// IncHTTPRateLimited counts a 429. bucket is anon or auth.
func IncHTTPRateLimited(bucket string) {
	httpRateLimited.WithLabelValues(bucket).Inc()
}
