package handlers

import (
	"context"
	"io"
	"net/http"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/observability"
	"gratia/internal/responses"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

// CreateResponse handles POST /v1/responses (LLM passthrough + native agents).
func CreateResponse(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx := r.Context()

	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		writeResponsesError(w, http.StatusBadRequest, "failed to read body")
		return
	}

	ctx, span := observability.StartSpan(ctx, "responses.create",
		attribute.String("langfuse.trace.name", "responses.create"),
		attribute.String("gen_ai.system", "bifrost"),
	)
	defer span.End()

	ctx, _ = llmgateway.WithUsageAccumulator(ctx)

	reqBody, err := responses.ParseRequestBody(rawBody)
	if err != nil {
		writeResponsesError(w, http.StatusBadRequest, err.Error())
		return
	}

	userIDStr, authErr := auth.CurrentUserID(ctx)
	if authErr != nil {
		writeResponsesError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}
	userID, err := uuid.Parse(userIDStr)
	if err != nil {
		writeResponsesError(w, http.StatusUnauthorized, "Unauthorized")
		return
	}

	queries := db.New(db.Pool)
	target, err := resolveChatTarget(ctx, queries, reqBody.Model)
	if err != nil {
		writeResponsesError(w, chatTargetHTTPStatus(err), err.Error())
		return
	}
	if !enforceChannelAgentModel(w, ctx, target) {
		return
	}
	if target.kind == chatTargetAgent {
		if message, allowed := agentExecutionGateMessage(ctx); !allowed {
			writeResponsesError(w, http.StatusServiceUnavailable, message)
			return
		}
	}

	if !runTokenQuotaPreCheck(w, ctx, queries, userID, target, reqBody) {
		return
	}

	publicModel := publicModelFromTarget(target, reqBody.Model)

	if target.kind == chatTargetAgent {
		runAgentResponses(w, ctx, r, start, userID, target, reqBody, rawBody, publicModel)
		return
	}

	if target.kind == chatTargetLLM && llmgateway.IsPoolLLM(target.llm) {
		runPoolLLMResponses(w, ctx, start, userID, target.llm, reqBody, rawBody)
		return
	}
	runLLMResponses(w, ctx, start, userID, reqBody, rawBody)
}

func runLLMResponses(w http.ResponseWriter, ctx context.Context, start time.Time, userID uuid.UUID, reqBody responses.RequestBody, rawBody []byte) {
	llm, upstreamBody, body, err := prepareResponsesBifrost(ctx, rawBody)
	if err != nil {
		writeResponsesError(w, http.StatusBadRequest, err.Error())
		return
	}

	latency := int(time.Since(start).Milliseconds())
	preview := responses.InputPreview(body.Input)

	if body.Stream {
		resp, err := forwardResponsesToBifrost(upstreamBody)
		if err != nil {
			writeResponsesError(w, http.StatusBadGateway, err.Error())
			return
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			b, _ := io.ReadAll(resp.Body)
			for k, v := range resp.Header {
				for _, vv := range v {
					w.Header().Add(k, vv)
				}
			}
			w.WriteHeader(resp.StatusCode)
			_, _ = w.Write(b)
			return
		}
		tokensIn, tokensOut, err := responses.ForwardBifrostResponsesStream(w, resp.Body)
		if err != nil {
			return
		}
		logResponsesUsage(ctx, userID, llm, body.Model, http.StatusOK, tokensIn, tokensOut, latency, true, activityMetadata{
			UserPromptPreview: preview,
		})
		return
	}

	resp, err := forwardResponsesToBifrost(upstreamBody)
	if err != nil {
		writeResponsesError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	status := resp.StatusCode
	for k, v := range resp.Header {
		for _, vv := range v {
			w.Header().Add(k, vv)
		}
	}
	w.WriteHeader(status)
	_, _ = w.Write(b)

	if status >= 400 {
		return
	}
	tokensIn, tokensOut := parseResponsesUsage(b)
	logResponsesUsage(ctx, userID, llm, body.Model, status, tokensIn, tokensOut, latency, false, activityMetadata{
		UserPromptPreview: preview,
		ResponsePreview:   responses.OutputPreview(b),
	})
}
