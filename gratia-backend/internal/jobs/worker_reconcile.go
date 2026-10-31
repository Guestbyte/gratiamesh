package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"

	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/observability"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// ReconcileBifrostWorker mirrors GratiaMesh's providers + LLMs into Bifrost.
// Scheduled periodically by ScheduleReconcileEvery; also runs on demand
// when the admin UI triggers a manual reconcile. The type assertion to
// *BifrostClient is intentional: ReconcileAll is not part of the Gateway
// interface to keep that interface narrow and testable.
type ReconcileBifrostWorker struct {
	Queries *db.Queries
	Gateway llmgateway.Gateway
}

type reconcileBifrostOutcome struct {
	Skipped            bool     `json:"skipped"`
	SkipReason         string   `json:"skip_reason,omitempty"`
	ProvidersTotal     int      `json:"providers_total"`
	ProvidersHealthy   int      `json:"providers_healthy"`
	ProvidersUnhealthy int      `json:"providers_unhealthy"`
	ProviderNames      []string `json:"provider_names,omitempty"`
	LLMsTotal          int      `json:"llms_total"`
	LLMsSynced         int      `json:"llms_synced"`
	LLMsSkipped        int      `json:"llms_skipped"`
	EstimatedHTTPCalls int      `json:"estimated_http_calls"`
	Error              string   `json:"error,omitempty"`
}

func (w *ReconcileBifrostWorker) Work(ctx context.Context, job *Job) error {
	log.Printf("[ReconcileBifrost] job_id=%d attempt=%d/%d", job.ID, job.Attempts, job.MaxAttempts)

	out := reconcileBifrostOutcome{}
	span := trace.SpanFromContext(ctx)
	if span != nil {
		span.SetAttributes(
			attribute.String("langfuse.trace.name", "bifrost.reconcile"),
			attribute.String("job.kind", KindReconcileBifrost),
			attribute.Int64("job.id", job.ID),
		)
	}

	need, err := BifrostMirrorRequired(ctx, w.Queries)
	if err != nil {
		return fmt.Errorf("bifrost mirror required: %w", err)
	}
	if !need {
		out.Skipped = true
		out.SkipReason = "no enabled provider uses upstream=bifrost"
		log.Printf("[ReconcileBifrost] %s", out.SkipReason)
		annotateReconcileSpan(span, out)
		return nil
	}

	client, ok := w.Gateway.(*llmgateway.BifrostClient)
	if !ok {
		out.Skipped = true
		out.SkipReason = "gateway is not BifrostClient"
		log.Printf("[ReconcileBifrost] %s", out.SkipReason)
		annotateReconcileSpan(span, out)
		return nil
	}

	statuses, err := client.ReconcileAll(ctx, w.Queries)
	if err != nil {
		out.Error = err.Error()
		annotateReconcileSpan(span, out)
		return fmt.Errorf("reconcile providers: %w", err)
	}
	out.ProvidersTotal = len(statuses)
	names := make([]string, 0, len(statuses))
	for _, s := range statuses {
		names = append(names, s.Name)
		if s.Healthy {
			out.ProvidersHealthy++
		} else {
			out.ProvidersUnhealthy++
		}
	}
	out.ProviderNames = names

	syncRes, err := client.SyncAllLLMs(ctx, w.Queries, llmgateway.SyncAllLLMsOptions{
		SkipUnchanged: true,
		Concurrency:   1, // one Bifrost key PUT at a time; avoids gateway overload and zombie overlap
	})
	out.LLMsTotal = syncRes.Total
	out.LLMsSynced = syncRes.Synced
	out.LLMsSkipped = syncRes.Skipped
	out.EstimatedHTTPCalls = syncRes.HTTPCalls + out.ProvidersTotal
	if err != nil {
		out.Error = err.Error()
		annotateReconcileSpan(span, out)
		return fmt.Errorf("reconcile llms: %w", err)
	}

	log.Printf("[ReconcileBifrost] job_id=%d providers=%d healthy=%d llms=%d synced=%d skipped=%d http~%d",
		job.ID, out.ProvidersTotal, out.ProvidersHealthy, out.LLMsTotal, out.LLMsSynced, out.LLMsSkipped, out.EstimatedHTTPCalls)
	annotateReconcileSpan(span, out)
	return nil
}

func annotateReconcileSpan(span trace.Span, out reconcileBifrostOutcome) {
	if span == nil || !span.IsRecording() {
		return
	}
	span.SetAttributes(
		attribute.Bool("bifrost.reconcile.skipped", out.Skipped),
		attribute.Int("bifrost.providers.total", out.ProvidersTotal),
		attribute.Int("bifrost.providers.healthy", out.ProvidersHealthy),
		attribute.Int("bifrost.providers.unhealthy", out.ProvidersUnhealthy),
		attribute.Int("bifrost.llms.total", out.LLMsTotal),
		attribute.Int("bifrost.llms.synced", out.LLMsSynced),
		attribute.Int("bifrost.llms.skipped", out.LLMsSkipped),
		attribute.Int("bifrost.http_calls_estimate", out.EstimatedHTTPCalls),
	)
	in, _ := json.Marshal(map[string]string{
		"description": "Sync gratia.llm_providers → Bifrost /api/providers, then each gratia.llms row → provider API keys",
		"job_kind":    KindReconcileBifrost,
	})
	outJSON, _ := json.Marshal(out)
	observability.AnnotateObservationIO(span, string(in), string(outJSON))
}
