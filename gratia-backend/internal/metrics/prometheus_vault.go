package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var vaultOps = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "gratiamesh_vault_operations_total",
	Help: "Vault catalog and resolve operations by operation and outcome.",
}, []string{"operation", "outcome"})

var vaultCallHTTP = promauto.NewCounterVec(prometheus.CounterOpts{
	Name: "gratiamesh_vault_call_http_total",
	Help: "Mediated sandbox call_http outcomes by consumer_kind and outcome.",
}, []string{"consumer_kind", "outcome"})

// IncVaultOp increments vault operation counters (bounded labels only).
func IncVaultOp(operation, outcome string) {
	vaultOps.WithLabelValues(operation, outcome).Inc()
}

// IncVaultCallHTTP increments mediated HTTP counters.
func IncVaultCallHTTP(consumerKind, outcome string) {
	vaultCallHTTP.WithLabelValues(consumerKind, outcome).Inc()
}
