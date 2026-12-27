package handlers

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/llmgateway"
	"gratia/internal/observability"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
)

func ChatCompletions(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	ctx := r.Context()

	rawBody, err := io.ReadAll(r.Body)
	if err != nil {
		meta := enrichChatRequestMeta(chatRequestMeta{}, r.Header.Get("User-Agent"), clientIPFromRequest(r))
		logChatStart(ctx, meta)
		logChatFailure(ctx, "read_body", meta, err)
		writeChatError(w, http.StatusBadRequest, "failed to read body")
		return
	}

	conv := observability.ConversationFromRequest(r, rawBody)
	if userIDStr, authErr := auth.CurrentUserID(ctx); authErr == nil && conv.UserID == "" {
		conv.UserID = userIDStr
	}
	ctx = observability.BindConversation(ctx, conv)

	ctx, span := observability.StartSpan(ctx, "chat.completions",
		attribute.String("langfuse.trace.name", "chat.completions"),
		attribute.String("langsmith.trace.name", "chat.completions"),
		attribute.String("langfuse.observation.type", "generation"),
		attribute.String("langsmith.span.kind", "llm"),
		attribute.String("gen_ai.system", "bifrost"),
	)
	defer span.End()
	defer func() {
		flushCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		observability.ForceFlush(flushCtx)
	}()

	// Attach a usage accumulator at the request boundary so that downstream
	// code (agent supervisor, Bifrost chat model) can record token counts
	// and the handler can read them back when persisting activity to
	// usage_log. Without this, agent path rows in the dashboard activity
	// stream come out with tokens_in/tokens_out = 0.
	ctx, _ = llmgateway.WithUsageAccumulator(ctx)

	meta := parseChatRequestMeta(rawBody)
	meta = enrichChatRequestMeta(meta, r.Header.Get("User-Agent"), clientIPFromRequest(r))
	logChatStart(ctx, meta)

	queries := db.New(db.Pool)
	target, err := resolveChatTarget(ctx, queries, meta.Model)
	if err != nil {
		logChatFailure(ctx, "prepare", meta, err)
		writeChatError(w, chatTargetHTTPStatus(err), err.Error())
		return
	}
	if !enforceChannelAgentModel(w, ctx, target) {
		return
	}
	if target.kind == chatTargetAgent {
		if message, allowed := agentExecutionGateMessage(ctx); !allowed {
			writeChatError(w, http.StatusServiceUnavailable, message)
			return
		}
	}
	if target.kind == chatTargetAgent {
		ctx = observability.BindResource(ctx, observability.Resource{
			Kind: "agent",
			ID:   target.agent.ID.String(),
			Name: target.agent.Name,
		})
	} else if target.kind == chatTargetLLM {
		ctx = observability.BindResource(ctx, observability.Resource{
			Kind: "llm",
			ID:   target.llm.ID.String(),
			Name: target.llm.Name,
		})
	}

	if userIDStr, authErr := auth.CurrentUserID(ctx); authErr == nil {
		if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
			subjects := guardrails.Subjects{UserID: userID}
			if target.kind == chatTargetAgent {
				subjects.AgentID = uuid.NullUUID{UUID: target.agent.ID, Valid: true}
				subjects.LLMID = target.agent.LLMID
			} else if target.kind == chatTargetLLM {
				subjects.LLMID = uuid.NullUUID{UUID: target.llm.ID, Valid: true}
			}
			d, qerr := guardrails.EvaluateTokenQuotas(ctx, queries, subjects, time.Now().UTC(), guardrails.EstimateInputTokens(string(rawBody)))
			if qerr != nil {
				logChatFailure(ctx, "token_quota", meta, qerr)
				writeChatError(w, http.StatusInternalServerError, "token quota check failed")
				return
			}
			if !d.Allow {
				webhooks.EmitUsageQuotaExceeded(ctx, d.Subject, d.Message, d.Period, d.Used, d.Limit, d.Reserved)
				writeTokenQuotaExceeded(w, d)
				return
			}
			alerts.MaybeQuotaWarning(ctx, queries, subjects, time.Now().UTC(), guardrails.EstimateInputTokens(string(rawBody)))
		}
	}

	if target.kind == chatTargetAgent {
		publicModelID := normalizeChatModelID(meta.Model)
		if meta.ToolsCount > 0 {
			if meta.Stream {
				if err := streamAgentToolsPassthrough(w, ctx, target.agent, rawBody, publicModelID); err != nil {
					var streamErr *agentStreamHTTPError
					if errors.As(err, &streamErr) {
						logChatFailure(ctx, "agent_tools_passthrough", meta, streamErr.Err)
						writeChatError(w, streamErr.Code, streamErr.Err.Error())
					} else {
						logChatFailure(ctx, "agent_tools_passthrough", meta, err)
						writeChatError(w, http.StatusBadGateway, err.Error())
					}
					return
				}
				agentLatency := int(time.Since(start).Milliseconds())
				if userIDStr, authErr := auth.CurrentUserID(ctx); authErr == nil {
					if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
						// Token accounting on the streaming passthrough path is
						// not yet available: Bifrost delivers usage in the final
						// SSE chunk which has already been forwarded to the
						// client. Persist a 0/0 row and flag the path so the
						// dashboard can show the value is untracked.
						extra := activityMetadata{
							UserPromptPreview: meta.LastUserPreview,
							UserAgent:         meta.UserAgent,
							ClientIP:          meta.ClientIP,
							BifrostModel:      "passthrough",
						}
						logAgentRunUsage(ctx, userID, nil, target.agent, http.StatusOK, agentLatency, "", "", 0, 0, extra)
					}
				}
				return
			}

			resp, statusCode, err := runAgentToolsPassthrough(ctx, target.agent, rawBody, publicModelID)
			if err != nil {
				if statusCode == 0 {
					statusCode = http.StatusBadGateway
				}
				logChatFailure(ctx, "agent_tools_passthrough", meta, err)
				writeChatError(w, statusCode, err.Error())
				return
			}
			agentLatency := int(time.Since(start).Milliseconds())
			// Passthrough path: resp is the upstream Bifrost body, not the
			// agent graph result. Skip logChatAgentSuccess (which assumes an
			// agent run) and use parseOpenAICompletionSummary directly.
			finish, preview, _, ok := parseOpenAICompletionSummary(resp)
			_ = ok
			extra := activityMetadata{
				UserPromptPreview: meta.LastUserPreview,
				UserAgent:         meta.UserAgent,
				ClientIP:          meta.ClientIP,
			}
			if finish != "" {
				extra.FinishReason = finish
			}
			if preview != "" {
				extra.ResponsePreview = preview
			}
			if tcs := toolCallRefsFromBody(resp); len(tcs) > 0 {
				extra.ResponseToolCalls = tcs
			}
			tokensIn, tokensOut := parseChatUsage(resp)
			if userIDStr, authErr := auth.CurrentUserID(ctx); authErr == nil {
				if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
					logAgentRunUsage(ctx, userID, nil, target.agent, statusCode, agentLatency, "", "", tokensIn, tokensOut, extra)
				}
			}

			writeAgentChatCompletion(w, resp)
			return
		}

		if meta.Stream {
			if err := streamAgentChatCompletions(w, ctx, rawBody, publicModelID); err != nil {
				var streamErr *agentStreamHTTPError
				if errors.As(err, &streamErr) {
					logChatFailure(ctx, "agent", meta, streamErr.Err)
					writeChatError(w, streamErr.Code, streamErr.Err.Error())
				} else {
					logChatFailure(ctx, "agent", meta, err)
					writeChatError(w, http.StatusBadGateway, err.Error())
				}
				return
			}
			agentLatency := int(time.Since(start).Milliseconds())
			if userIDStr, authErr := auth.CurrentUserID(ctx); authErr == nil {
				if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
					var tokensIn, tokensOut int32
					if acc := llmgateway.UsageAccumulatorFromContext(ctx); acc != nil {
						tokensIn, tokensOut = acc.PromptTokens, acc.CompletionTokens
					}
					logAgentRunUsage(ctx, userID, nil, target.agent, http.StatusOK, agentLatency, "", "", tokensIn, tokensOut, activityMetadata{
						UserPromptPreview: meta.LastUserPreview,
						UserAgent:         meta.UserAgent,
						ClientIP:          meta.ClientIP,
					})
				}
			}
			return
		}

		resp, statusCode, err := runAgentChatCompletions(ctx, rawBody)
		if err != nil {
			if statusCode == 0 {
				statusCode = http.StatusBadGateway
			}
			logChatFailure(ctx, "agent", meta, err)
			writeChatError(w, statusCode, err.Error())
			return
		}
		agentLatency := int(time.Since(start).Milliseconds())
		logChatAgentSuccess(ctx, meta, target.agent, agentLatency, resp)

		if userIDStr, authErr := auth.CurrentUserID(ctx); authErr == nil {
			if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
				var tokensIn, tokensOut int32
				if acc := llmgateway.UsageAccumulatorFromContext(ctx); acc != nil {
					tokensIn, tokensOut = acc.PromptTokens, acc.CompletionTokens
				}
				finish, preview, _, ok := parseOpenAICompletionSummary(resp)
				_ = ok
				extra := activityMetadata{
					UserPromptPreview: meta.LastUserPreview,
					UserAgent:         meta.UserAgent,
					ClientIP:          meta.ClientIP,
				}
				if finish != "" {
					extra.FinishReason = finish
				}
				if preview != "" {
					extra.ResponsePreview = preview
				}
				if tcs := toolCallRefsFromBody(resp); len(tcs) > 0 {
					extra.ResponseToolCalls = tcs
				}
				logAgentRunUsage(ctx, userID, nil, target.agent, statusCode, agentLatency, "", "", tokensIn, tokensOut, extra)
			}
		}

		writeAgentChatCompletion(w, resp)
		return
	}

	var llm db.GratiaLLM
	var upstreamBody []byte
	var bifrostModel string
	var body []byte
	var statusCode int
	if target.kind == chatTargetLLM && llmgateway.IsPoolLLM(target.llm) {
		span.SetAttributes(attribute.String("gen_ai.request.model", target.llm.Name))
		upstreamBody = rawBody
		if meta.Stream {
			resp, resolved, upModel, perr := openPoolChatStream(ctx, queries, target.llm, rawBody, nil)
			if perr != nil {
				logChatFailure(ctx, "pool_stream", meta, perr)
				code := http.StatusBadGateway
				if errors.Is(perr, llmgateway.ErrPoolNoHealthyMembers) {
					code = http.StatusServiceUnavailable
				}
				writeChatError(w, code, perr.Error())
				return
			}
			defer resp.Body.Close()
			llm = resolved
			bifrostModel = upModel
			statusCode = resp.StatusCode
			for k, v := range resp.Header {
				for _, vv := range v {
					w.Header().Add(k, vv)
				}
			}
			w.Header().Set("X-Accel-Buffering", "no")
			flusher, _ := w.(http.Flusher)
			w.WriteHeader(statusCode)
			if flusher != nil {
				flusher.Flush()
			}
			servePoolChatStream(w, ctx, start, resp, llm, target.llm.Name, bifrostModel, meta)
			return
		}
		var perr error
		body, statusCode, llm, bifrostModel, perr = executePoolChatCompletion(ctx, queries, target.llm, rawBody, target.llm.Name, nil)
		if perr != nil {
			logChatFailure(ctx, "pool", meta, perr)
			writeChatError(w, statusCode, perr.Error())
			return
		}
	} else {
		var err error
		llm, upstreamBody, err = prepareChatBifrost(ctx, rawBody)
		if err != nil {
			logChatFailure(ctx, "prepare", meta, err)
			writeChatError(w, http.StatusBadRequest, err.Error())
			return
		}
		bifrostModel = bifrostModelFromBody(upstreamBody)
		span.SetAttributes(attribute.String("gen_ai.request.model", meta.Model))
		if meta.Stream {
			resp, err := forwardChatUpstream(ctx, llm, upstreamBody)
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
			body, statusCode, err = invokeLLMChat(ctx, llm, upstreamBody)
			if err != nil {
				logChatFailure(ctx, "upstream", meta, err)
				writeChatError(w, http.StatusBadGateway, err.Error())
				return
			}
		}
	}

	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := parseChatUsage(body)
	annotateChatCompletionTrace(span, upstreamBody, body, bifrostModel, tokensIn, tokensOut)

	if statusCode >= 400 {
		logChatUpstreamIssue(ctx, meta, llm, bifrostModel, statusCode, latency, body)
	} else {
		logChatSuccess(ctx, meta, llm, bifrostModel, statusCode, latency, tokensIn, tokensOut, body)
	}

	if userIDStr, err := auth.CurrentUserID(ctx); err == nil {
		if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
			finish, preview, _, ok := parseOpenAICompletionSummary(body)
			_ = ok
			extra := activityMetadata{
				UserPromptPreview: meta.LastUserPreview,
				UserAgent:         meta.UserAgent,
				ClientIP:          meta.ClientIP,
				BifrostModel:      bifrostModel,
			}
			if statusCode >= 400 {
				if detail := summarizeUpstreamError(body); detail != "" {
					extra.ErrorMessage = detail
				}
			}
			if finish != "" {
				extra.FinishReason = finish
			}
			if preview != "" {
				extra.ResponsePreview = preview
			}
			if tcs := toolCallRefsFromBody(body); len(tcs) > 0 {
				extra.ResponseToolCalls = tcs
			}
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
				extra,
			)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	_, _ = io.Copy(w, bytes.NewReader(body))
}

// servePoolChatStream forwards a Model Pool SSE response and records its usage.
func servePoolChatStream(w http.ResponseWriter, ctx context.Context, start time.Time, resp *http.Response, llm db.GratiaLLM, poolName, bifrostModel string, meta chatRequestMeta) {
	statusCode := resp.StatusCode
	flusher, _ := w.(http.Flusher)
	streamBody, rerr := newUpstreamModelRewriter(resp.Body, poolName)
	if rerr != nil {
		return
	}
	var streamed bytes.Buffer
	buf := make([]byte, 4096)
	for {
		if ctx.Err() != nil {
			return
		}
		n, readErr := streamBody.Read(buf)
		if n > 0 {
			_, _ = streamed.Write(buf[:n])
			if _, writeErr := w.Write(buf[:n]); writeErr != nil {
				return
			}
			if flusher != nil {
				flusher.Flush()
			}
		}
		if readErr != nil {
			break
		}
	}
	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := parseChatUsage(streamed.Bytes())
	if userIDStr, uerr := auth.CurrentUserID(ctx); uerr == nil {
		if userID, parseErr := uuid.Parse(userIDStr); parseErr == nil {
			logChatCompletionUsage(ctx, userID, llm, poolName, statusCode, tokensIn, tokensOut, latency, true, "raw", activityMetadata{
				UserPromptPreview: meta.LastUserPreview,
				UserAgent:         meta.UserAgent,
				ClientIP:          meta.ClientIP,
				BifrostModel:      bifrostModel,
			})
		}
	}
}
