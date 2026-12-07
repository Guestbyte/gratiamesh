package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
)

var (
	dpRecordsRead = promauto.NewCounter(prometheus.CounterOpts{
		Name: "gratia_data_product_records_read_total",
		Help: "Data product record list/get operations",
	})
	dpRecordsWrite = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gratia_data_product_records_write_total",
		Help: "Data product record write operations by source",
	}, []string{"source"})
	dpMaterialize = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gratia_data_product_materialize_total",
		Help: "MaterializeRecordsJob outcomes",
	}, []string{"result"})
	diDiscoverRuns = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gratia_di_discover_runs_total",
		Help: "Data Intelligence discover job outcomes",
	}, []string{"result"})
	dpContractRefused = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gratia_data_contract_refused_total",
		Help: "Agent tool calls refused because a bound data product contract is failing (consumption_policy=refuse)",
	}, []string{"tool", "status"})
	dpPendingFieldOps = promauto.NewCounterVec(prometheus.CounterOpts{
		Name: "gratia_data_product_pending_field_total",
		Help: "Pending schema field accept/reject operations",
	}, []string{"op"})
)

func IncDataProductRecordsRead() { dpRecordsRead.Inc() }

func IncDataProductRecordsWrite(source string) {
	dpRecordsWrite.WithLabelValues(source).Inc()
}

func IncDataProductMaterialize(result string) {
	dpMaterialize.WithLabelValues(result).Inc()
}

func IncDIDiscoverRun(result string) {
	diDiscoverRuns.WithLabelValues(result).Inc()
}

func IncDataProductPendingField(op string) {
	dpPendingFieldOps.WithLabelValues(op).Inc()
}

func IncDataContractRefused(tool, status string) {
	dpContractRefused.WithLabelValues(tool, status).Inc()
}
