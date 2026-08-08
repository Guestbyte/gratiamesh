package observability

// otlpExporterConfig is a vendor-agnostic OTLP/HTTP traces destination.
type otlpExporterConfig struct {
	Backend   string // langsmith | langfuse | otlp (logging only)
	TracesURL string
	Headers   map[string]string
}
