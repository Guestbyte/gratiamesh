package observability

import (
	"context"
	"log"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.24.0"
	"go.opentelemetry.io/otel/trace"
)

var (
	tracer        trace.Tracer
	traceProvider *sdktrace.TracerProvider
)

func InitTracer(serviceName string) func() {
	if strings.EqualFold(strings.TrimSpace(os.Getenv("OTEL_SDK_DISABLED")), "true") || strings.EqualFold(strings.TrimSpace(os.Getenv("OTEL_TRACES_EXPORTER")), "none") {
		tracer = otel.Tracer(serviceName)
		return func() {}
	}

	// Prefer LangSmith when LANGSMITH_TRACING + API key are set (platform UI vars).
	if cfg := langsmithOTLPConfigFromEnv(); cfg != nil {
		if err := initOTLPTracer(serviceName, cfg.TracesURL, cfg.Headers); err != nil {
			log.Printf("[observability] LangSmith OTLP init failed: %v", err)
		} else {
			log.Printf("[observability] LangSmith OTLP enabled url=%s project=%s", cfg.TracesURL, langsmithProjectFromEnv())
			return shutdownTracer
		}
	}

	if cfg := langfuseOTLPConfigFromEnv(); cfg != nil {
		if err := initOTLPTracer(serviceName, cfg.TracesURL, cfg.Headers); err != nil {
			log.Printf("[observability] Langfuse OTLP init failed: %v", err)
		} else {
			log.Printf("[observability] Langfuse OTLP enabled url=%s", cfg.TracesURL)
			return shutdownTracer
		}
	}

	if endpoint := otlpTracesEndpointFromEnv(); endpoint != "" {
		if err := initOTLPTracer(serviceName, endpoint, parseOTLPHeadersFromEnv()); err != nil {
			log.Printf("[observability] OTLP init failed: %v", err)
		} else {
			log.Printf("[observability] OTLP traces enabled url=%s", endpoint)
			return shutdownTracer
		}
	}

	exporter := strings.TrimSpace(os.Getenv("OTEL_TRACES_EXPORTER"))
	if strings.EqualFold(exporter, "stdout") {
		return initStdoutTracer(serviceName)
	}

	tracer = otel.Tracer(serviceName)
	return func() {}
}

func initOTLPTracer(serviceName, endpointURL string, headers map[string]string) error {
	ctx := context.Background()
	opts := []otlptracehttp.Option{
		otlptracehttp.WithEndpointURL(endpointURL),
	}
	if len(headers) > 0 {
		opts = append(opts, otlptracehttp.WithHeaders(headers))
	}

	exporter, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		tracer = otel.Tracer(serviceName)
		return err
	}

	res, _ := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(serviceName)),
	)

	traceProvider = sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter, sdktrace.WithBatchTimeout(2*time.Second)),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(traceProvider)
	tracer = traceProvider.Tracer(serviceName)
	return nil
}

func parseOTLPHeadersFromEnv() map[string]string {
	raw := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_HEADERS"))
	if raw == "" {
		return nil
	}
	out := map[string]string{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		k, v, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		out[strings.TrimSpace(k)] = strings.TrimSpace(v)
	}
	return out
}

func shutdownTracer() {
	if traceProvider == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := traceProvider.Shutdown(ctx); err != nil {
		log.Printf("[observability] tracer shutdown: %v", err)
	}
}

// ForceFlush exports pending spans (call after chat/agent handlers).
func ForceFlush(ctx context.Context) {
	if traceProvider == nil {
		return
	}
	if err := traceProvider.ForceFlush(ctx); err != nil {
		log.Printf("[observability] trace flush: %v", err)
	}
}

func initStdoutTracer(serviceName string) func() {
	exporter, err := stdouttrace.New(stdouttrace.WithPrettyPrint())
	if err != nil {
		tracer = otel.Tracer(serviceName)
		return func() {}
	}

	res, _ := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(serviceName)),
	)

	traceProvider = sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exporter),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(traceProvider)
	tracer = traceProvider.Tracer(serviceName)
	log.Printf("[observability] stdout trace exporter enabled")

	return shutdownTracer
}

func Tracer() trace.Tracer {
	if tracer == nil {
		tracer = otel.Tracer(ServiceName())
	}
	return tracer
}

func StartSpan(ctx context.Context, name string, attrs ...attribute.KeyValue) (context.Context, trace.Span) {
	merged := attrsFromContext(ctx)
	if len(attrs) > 0 {
		merged = append(merged, attrs...)
	}
	if len(merged) == 0 {
		return Tracer().Start(ctx, name)
	}
	return Tracer().Start(ctx, name, trace.WithAttributes(merged...))
}
