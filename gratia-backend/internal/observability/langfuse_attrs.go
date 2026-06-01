package observability

import (
	"encoding/json"
	"strings"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

const langfuseAttrMaxLen = 32000

// AnnotateObservationIO sets Langfuse input/output on a span.
func AnnotateObservationIO(span trace.Span, input, output string) {
	if span == nil || !span.IsRecording() {
		return
	}
	if input = truncateLangfuseAttr(input); input != "" {
		span.SetAttributes(
			attribute.String("langfuse.observation.input", input),
		)
	}
	if output = truncateLangfuseAttr(output); output != "" {
		span.SetAttributes(
			attribute.String("langfuse.observation.output", output),
		)
	}
}

// AnnotateGeneration marks an LLM call for Langfuse with prompt, completion and usage.
func AnnotateGeneration(span trace.Span, model, promptJSON, completionJSON string, promptTokens, completionTokens int) {
	if span == nil || !span.IsRecording() {
		return
	}
	attrs := []attribute.KeyValue{
		attribute.String("langfuse.observation.type", "generation"),
		attribute.String("gen_ai.system", "bifrost"),
	}
	if model != "" {
		attrs = append(attrs,
			attribute.String("gen_ai.request.model", model),
			attribute.String("langfuse.observation.model.name", model),
		)
	}
	if promptJSON = truncateLangfuseAttr(promptJSON); promptJSON != "" {
		attrs = append(attrs,
			attribute.String("gen_ai.prompt", promptJSON),
			attribute.String("langfuse.observation.input", promptJSON),
		)
	}
	if completionJSON = truncateLangfuseAttr(completionJSON); completionJSON != "" {
		attrs = append(attrs,
			attribute.String("gen_ai.completion", completionJSON),
			attribute.String("langfuse.observation.output", completionJSON),
		)
	}
	if promptTokens > 0 {
		attrs = append(attrs, attribute.Int("gen_ai.usage.input_tokens", promptTokens))
	}
	if completionTokens > 0 {
		attrs = append(attrs, attribute.Int("gen_ai.usage.output_tokens", completionTokens))
	}
	if promptTokens > 0 || completionTokens > 0 {
		usage, _ := json.Marshal(map[string]int{
			"input":  promptTokens,
			"output": completionTokens,
			"total":  promptTokens + completionTokens,
		})
		attrs = append(attrs, attribute.String("langfuse.observation.usage_details", string(usage)))
	}
	span.SetAttributes(attrs...)
}

func truncateLangfuseAttr(s string) string {
	return TruncateForLangfuse(s)
}

// TruncateForLangfuse limits attribute size for Langfuse OTLP export.
func TruncateForLangfuse(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= langfuseAttrMaxLen {
		return s
	}
	return s[:langfuseAttrMaxLen] + "…"
}
