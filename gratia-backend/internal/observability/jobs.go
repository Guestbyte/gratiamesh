package observability

import (
	"context"
	"time"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
)

// RunBackgroundJob wraps a dequeued background job worker with a Langfuse span.
func RunBackgroundJob(ctx context.Context, kind string, jobID int64, fn func(context.Context) error) error {
	ctx, span := StartSpan(ctx, "background_job",
		attribute.String("langfuse.trace.name", "background_job"),
		attribute.String("langfuse.observation.type", "span"),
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

// RunScheduledTask wraps a periodic scheduler tick with a Langfuse span.
func RunScheduledTask(ctx context.Context, name string, fn func(context.Context) error) error {
	ctx, span := StartSpan(ctx, "scheduled_task."+name,
		attribute.String("langfuse.trace.name", "scheduled_task"),
		attribute.String("langfuse.observation.type", "span"),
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

func flushAfterJob() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ForceFlush(ctx)
}
