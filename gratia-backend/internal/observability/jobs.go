package observability

import (
	"context"
	"os"
	"strings"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// BackgroundJobTraceName returns the Langfuse trace title for a job kind.
func BackgroundJobTraceName(kind string) string {
	switch kind {
	case "ReconcileBifrostJob":
		return "bifrost.reconcile"
	case "SyncKnowledgeWebJob":
		return "knowledge.web_sync"
	case "SyncKnowledgeS3Job":
		return "knowledge.s3_sync"
	case "IngestKnowledgeDocumentJob":
		return "knowledge.ingest_document"
	case "ReindexKnowledgeJob":
		return "knowledge.reindex"
	case "AgentRunJob":
		return "agent.run"
	default:
		return "background_job." + kind
	}
}

// RunBackgroundJob wraps a dequeued background job worker with a Langfuse span.
func RunBackgroundJob(ctx context.Context, kind string, jobID int64, fn func(context.Context) error) error {
	traceName := BackgroundJobTraceName(kind)
	ctx, span := StartSpan(ctx, "background_job",
		attribute.String("langfuse.trace.name", traceName),
		attribute.String("langsmith.trace.name", traceName),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("langsmith.span.kind", "chain"),
		attribute.String("job.kind", kind),
		attribute.Int64("job.id", jobID),
	)
	defer span.End()
	defer flushAfterJob()

	err := fn(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return err
}

// RunScheduledTask runs a periodic tick. Spans are opt-in via
// GRATIA_TRACE_SCHEDULED_TASKS=true — otherwise LangSmith fills with noise
// and drowns agent/LLM traces.
func RunScheduledTask(ctx context.Context, name string, fn func(context.Context) error) error {
	if !traceScheduledTasksEnabled() {
		return fn(ctx)
	}
	ctx, span := StartSpan(ctx, "scheduled_task."+name,
		attribute.String("langfuse.trace.name", "scheduled_task"),
		attribute.String("langsmith.trace.name", "scheduled_task."+name),
		attribute.String("langfuse.observation.type", "span"),
		attribute.String("langsmith.span.kind", "chain"),
		attribute.String("scheduled_task.name", name),
	)
	defer span.End()
	defer flushAfterJob()

	err := fn(ctx)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, err.Error())
	}
	return err
}

func traceScheduledTasksEnabled() bool {
	v := strings.TrimSpace(strings.ToLower(os.Getenv("GRATIA_TRACE_SCHEDULED_TASKS")))
	return v == "1" || v == "true" || v == "yes" || v == "on"
}

func flushAfterJob() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ForceFlush(ctx)
}
