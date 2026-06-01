package handlers

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"time"

	"gratia/internal/auth"
	"gratia/internal/observability"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

func ChatCompletions(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx := r.Context()
	ctx, span := observability.StartSpan(ctx, "chat.completions",
		attribute.String("langfuse.trace.name", "chat.completions"),
		attribute.String("langfuse.observation.type", "generation"),
		attribute.String("gen_ai.system", "bifrost"),
	)
	defer span.End()
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		observability.ForceFlush(flushCtx)
	}()

	meta := chatRequestMeta{}

	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		logChatFailure(ctx, "read_body", meta, err)
		writeChatError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	meta = parseChatRequestMeta(rawBody)

	llm, upstreamBody, err := prepareChatBifrost(ctx, rawBody)
	if err != nil {
		logChatFailure(ctx, "prepare", meta, err)
		writeChatError(w, http.StatusBadRequest, err.Error())
		return
	}
	bifrostModel := bifrostModelFromBody(upstreamBody)
	span.SetAttributes(attribute.String("gen_ai.request.model", meta.Model))

	var body []byte
	var statusCode int
	if meta.Stream {
		resp, err := forwardChatToBifrost(upstreamBody)
		if err != nil {
			logChatFailure(ctx, "upstream", meta, err)
			writeChatError(w, http.StatusBadGateway, err.Error())
			return
		}
		defer resp.Body.Close()
		body, err = io.ReadAll(resp.Body)
		if err != nil {
			logChatFailure(ctx, "read_response", meta, err)
			writeChatError(w, http.StatusBadGateway, "failed to read upstream response")
			return
		}
		statusCode = resp.StatusCode
		for k, v := range resp.Header {
			for _, vv := range v {
				w.Header().Add(k, vv)
			}
		}
	} else {
		var err error
		body, statusCode, err = invokeBifrostChat(ctx, upstreamBody)
		if err != nil {
			logChatFailure(ctx, "upstream", meta, err)
			writeChatError(w, http.StatusBadGateway, err.Error())
			return
		}
	}

	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := parseChatUsage(body)
	annotateChatCompletionTrace(span, upstreamBody, body, bifrostModel, tokensIn, tokensOut)

	if statusCode >= 400 {
		logChatUpstreamIssue(ctx, meta, llm, bifrostModel, statusCode, latency, body)
	} else {
		logChatSuccess(ctx, meta, llm, bifrostModel, statusCode, latency, tokensIn, tokensOut)
	}

	if userIDStr, err := auth.CurrentUserID(ctx); err == nil {
		if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
			logChatCompletionUsage(
				ctx,
				userID,
				llm,
				meta.Model,
				statusCode,
				tokensIn,
				tokensOut,
				latency,
				meta.Stream,
				"raw",
			)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, _ = io.Copy(w, bytes.NewReader(body))
}
