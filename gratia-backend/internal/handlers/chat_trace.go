package handlers

import (
	"gratia/internal/observability"

	"go.opentelemetry.io/otel/trace"
)

func annotateChatCompletionTrace(span trace.Span, requestBody, responseBody []byte, model string, tokensIn, tokensOut int32) {
	if span == nil || !span.IsRecording() {
		return
	}
	promptJSON := observability.PromptJSONFromChatRequestBody(requestBody)
	completionJSON, pIn, cOut := observability.CompletionJSONFromChatResponse(responseBody)
	if tokensIn == 0 && pIn > 0 {
		tokensIn = int32(pIn)
	}
	if tokensOut == 0 && cOut > 0 {
		tokensOut = int32(cOut)
	}
	if completionJSON == "" && len(responseBody) > 0 {
		completionJSON = observability.TruncateForLangfuse(string(responseBody))
	}
	observability.AnnotateGeneration(span, model, promptJSON, completionJSON, int(tokensIn), int(tokensOut))
}
