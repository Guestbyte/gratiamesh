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
)

func IncDataProductRecordsRead() { dpRecordsRead.Inc() }

func IncDataProductRecordsWrite(source string) {
	dpRecordsWrite.WithLabelValues(source).Inc()
}

func IncDataProductMaterialize(result string) {
	dpMaterialize.WithLabelValues(result).Inc()
}
