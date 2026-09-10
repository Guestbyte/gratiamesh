package metrics

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestWriteDataPrometheus_counters(t *testing.T) {
	ResetDataMetricsForTest()
	IncIngestDocument("ok")
	IncIngestDocument("skipped")
	IncIngestDocument("error")
	AddSyncResult("s3", 3, 1)
	ObserveDatasourceProbe("postgresql", true, 12*time.Millisecond)

	var buf bytes.Buffer
	WriteDataPrometheus(&buf)
	out := buf.String()
	for _, want := range []string{
		"gratia_ingest_documents_total{outcome=\"ok\"} 1",
		"gratia_ingest_documents_total{outcome=\"skipped\"} 1",
		"gratia_ingest_documents_total{outcome=\"error\"} 1",
		`gratia_sync_enqueued_total{source_type="s3"} 3`,
		`gratia_sync_tombstoned_total{source_type="s3"} 1`,
		`gratia_datasource_probes_total{kind="postgresql",result="ok"} 1`,
		"gratia_knowledge_embedding_coverage",
		"gratia_pg_database_bytes",
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q in:\n%s", want, out)
		}
	}
}
