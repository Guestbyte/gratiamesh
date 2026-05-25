package handlers

import (
	"bytes"
	"io"
	"net/http"
	"time"

	"gratia/internal/auth"

	"github.com/google/uuid"
)

func ChatCompletions(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx := r.Context()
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

	resp, err := forwardChatToBifrost(upstreamBody)
	if err != nil {
		logChatFailure(ctx, "upstream", meta, err)
		writeChatError(w, http.StatusBadGateway, err.Error())
		return
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		logChatFailure(ctx, "read_response", meta, err)
		writeChatError(w, http.StatusBadGateway, "failed to read upstream response")
		return
	}

	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := parseChatUsage(body)

	if resp.StatusCode >= 400 {
		logChatUpstreamIssue(ctx, meta, llm, bifrostModel, resp.StatusCode, latency, body)
	} else {
		logChatSuccess(ctx, meta, llm, bifrostModel, resp.StatusCode, latency, tokensIn, tokensOut)
	}

	if userIDStr, err := auth.CurrentUserID(ctx); err == nil {
		if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
			logChatCompletionUsage(
				ctx,
				userID,
				llm,
				meta.Model,
				resp.StatusCode,
				tokensIn,
				tokensOut,
				latency,
				meta.Stream,
				"raw",
			)
		}
	}

	for k, v := range resp.Header {
		for _, vv := range v {
			w.Header().Add(k, vv)
		}
	}
	w.WriteHeader(resp.StatusCode)
	_, _ = io.Copy(w, bytes.NewReader(body))
}
