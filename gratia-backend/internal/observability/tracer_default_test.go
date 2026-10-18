package observability

import (
	"testing"
)

func TestInitTracerKeepsRawSpanExportOptIn(t *testing.T) {
	for _, name := range []string{
		"LANGSMITH_TRACING", "LANGSMITH_API_KEY", "LANGFUSE_SECRET_KEY", "LANGFUSE_PUBLIC_KEY",
		"OTEL_EXPORTER_OTLP_TRACES_ENDPOINT", "OTEL_EXPORTER_OTLP_ENDPOINT", "OTEL_TRACES_EXPORTER", "OTEL_SDK_DISABLED",
	} {
		t.Setenv(name, "")
	}
	resetTracerForTest()
	shutdown := InitTracer("test-service")
	if traceProvider != nil {
		t.Fatal("raw prompt/tool span export must remain opt-in; native run traces are persisted internally")
	}
	shutdown()

	t.Setenv("OTEL_TRACES_EXPORTER", "none")
	resetTracerForTest()
	shutdown = InitTracer("test-service")
	defer shutdown()
	if traceProvider != nil {
		t.Fatal("OTEL_TRACES_EXPORTER=none must opt out of trace export")
	}

	t.Setenv("OTEL_TRACES_EXPORTER", "stdout")
	resetTracerForTest()
	shutdown = InitTracer("test-service")
	defer shutdown()
	if traceProvider == nil {
		t.Fatal("explicit stdout exporter must enable span export")
	}
}

func resetTracerForTest() {
	if traceProvider != nil {
		shutdownTracer()
	}
	traceProvider = nil
	tracer = nil
}
