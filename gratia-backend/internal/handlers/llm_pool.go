package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/httpx"
	"gratia/internal/llmgateway"
	"gratia/internal/llmutil"
	"gratia/internal/responses"

	"github.com/google/uuid"
)

type llmPoolRefResponse struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Enabled bool   `json:"enabled"`
}

func validatePoolLLMWrite(ctx context.Context, q *db.Queries, req *LLMRequest, existing *db.GratiaLLM, extraJSON []byte) ([]byte, error) {
	isPoolReq := llmutil.IsPool(req.Provider, extraJSON)
	if existing != nil {
		wasPool := llmgateway.IsPoolLLM(*existing)
		if wasPool != isPoolReq {
			return nil, errors.New("cannot convert a real LLM into a model pool or vice versa")
		}
		// If a real LLM's type changes away from "llm", make sure no pool references it.
		if !wasPool && llmTypeFromExtraJSON(extraJSON) != llmTypeChat {
			if pools, err := findPoolsReferencingLLM(ctx, q, existing.ID); err == nil && len(pools) > 0 {
				return nil, fmt.Errorf("cannot change model type: referenced by %d model pool(s)", len(pools))
			}
		}
	}
	if !isPoolReq {
		return extraJSON, nil
	}

	req.Provider = llmutil.PoolProvider
	req.ModelName = strings.TrimSpace(req.Name)
	req.Type = llmTypeChat

	// Pool name must not collide with another LLM's model_name or an agent indicator.
	selfID := uuid.Nil
	if existing != nil {
		selfID = existing.ID
	}
	if other, err := q.GetLLMByModelName(ctx, req.ModelName); err == nil && other.ID != selfID {
		return nil, fmt.Errorf("pool name %q collides with existing LLM model_name (%s)", req.ModelName, other.Name)
	}
	if ag, err := q.GetAgentByIndicator(ctx, req.ModelName); err == nil && ag.ID != uuid.Nil {
		return nil, fmt.Errorf("pool name %q collides with existing agent indicator", req.ModelName)
	}

	cfg, ok, err := llmgateway.ParsePoolRouteConfig(extraJSON)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, errors.New("model pool requires extra.gm.route configuration")
	}

	allLLMs, err := q.ListLLMs(ctx)
	if err != nil {
		return nil, fmt.Errorf("load LLMs for pool validation: %w", err)
	}
	lookup := make(map[string]db.GratiaLLM, len(allLLMs))
	for _, row := range allLLMs {
		lookup[row.ID.String()] = row
	}
	if err := llmgateway.ValidatePoolConfig(cfg, selfID, lookup); err != nil {
		return nil, err
	}

	// Write back normalized route config inside extra.gm.route.
	root := map[string]any{}
	_ = json.Unmarshal(extraJSON, &root)
	env, _ := root[extraEnvelopeKey].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	env["type"] = llmTypeChat
	env["route"] = cfg
	root[extraEnvelopeKey] = env
	return json.Marshal(root)
}

func findPoolsReferencingLLM(ctx context.Context, q *db.Queries, llmID uuid.UUID) ([]llmPoolRefResponse, error) {
	all, err := q.ListLLMs(ctx)
	if err != nil {
		return nil, err
	}
	var out []llmPoolRefResponse
	for _, row := range all {
		if !llmgateway.IsPoolLLM(row) || row.ID == llmID {
			continue
		}
		for _, ref := range llmgateway.PoolMemberLLMRefs(row.Extra) {
			if ref == llmID {
				out = append(out, llmPoolRefResponse{
					ID:      row.ID.String(),
					Name:    row.Name,
					Enabled: row.Enabled,
				})
				break
			}
		}
	}
	return out, nil
}

func loadLLMPoolReferenceCounts(llms []db.GratiaLLM) map[uuid.UUID]int64 {
	counts := make(map[uuid.UUID]int64)
	for _, row := range llms {
		if !llmgateway.IsPoolLLM(row) {
			continue
		}
		for _, ref := range llmgateway.PoolMemberLLMRefs(row.Extra) {
			counts[ref]++
		}
	}
	return counts
}

// LLMPoolHealth handles GET /api/v1/llm/{id}/pool/health.
func LLMPoolHealth(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if !llmgateway.IsPoolLLM(llm) {
		httpx.WriteError(w, http.StatusBadRequest, "LLM is not a model pool")
		return
	}
	report, err := llmgateway.PoolHealthSummary(ctx, queries, llm, llmgateway.DefaultModelHealth, time.Now())
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(report)
}

// LLMPoolSimulate handles POST /api/v1/llm/{id}/pool/simulate (zero tokens).
func LLMPoolSimulate(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
		return
	}
	var req struct {
		FailedLLMIDs         []string `json:"failed_llm_ids"`
		RequireCapabilities  []string `json:"require_capabilities"`
		EstimatedInputTokens int      `json:"estimated_input_tokens"`
		MaxOutputTokens      int      `json:"max_output_tokens"`
		Query                string   `json:"query"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	llm, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if !llmgateway.IsPoolLLM(llm) {
		httpx.WriteError(w, http.StatusBadRequest, "LLM is not a model pool")
		return
	}
	failed := make(map[string]bool, len(req.FailedLLMIDs))
	for _, f := range req.FailedLLMIDs {
		if s := strings.TrimSpace(f); s != "" {
			failed[s] = true
		}
	}
	sim, err := llmgateway.SimulatePool(ctx, queries, llm, llmgateway.PoolRequestRequirements{
		RequireCapabilities:   req.RequireCapabilities,
		EstimatedInputTokens:  req.EstimatedInputTokens,
		MaxOutputTokens:       req.MaxOutputTokens,
		SimulatedFailedLLMIDs: failed,
		SelectorQuery:         req.Query,
	}, llmgateway.DefaultModelHealth, time.Now())
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(sim)
}

// LLMPoolPin handles POST /api/v1/llm/{id}/pool/pin (set or clear admin pin).
func LLMPoolPin(w http.ResponseWriter, r *http.Request) {
	id, ok := parseLLMID(w, r)
	if !ok {
		return
	}
	var req struct {
		PinnedLLMID     string `json:"pinned_llm_id"`
		ReasoningEffort string `json:"pinned_reasoning_effort"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	existing, err := queries.GetLLMByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "not found")
		return
	}
	if !llmgateway.IsPoolLLM(existing) {
		httpx.WriteError(w, http.StatusBadRequest, "LLM is not a model pool")
		return
	}
	cfg, okCfg, err := llmgateway.ParsePoolRouteConfig(existing.Extra)
	if err != nil || !okCfg {
		httpx.WriteError(w, http.StatusBadRequest, "invalid pool configuration")
		return
	}
	cfg.PinnedLLMID = strings.TrimSpace(req.PinnedLLMID)
	cfg.PinnedEffort = strings.TrimSpace(req.ReasoningEffort)
	cfg = llmgateway.NormalizePoolRouteConfig(cfg)

	allLLMs, err := queries.ListLLMs(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_pool", err)
		return
	}
	lookup := make(map[string]db.GratiaLLM, len(allLLMs))
	for _, row := range allLLMs {
		lookup[row.ID.String()] = row
	}
	if err := llmgateway.ValidatePoolConfig(cfg, existing.ID, lookup); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}

	root := map[string]any{}
	_ = json.Unmarshal(existing.Extra, &root)
	env, _ := root[extraEnvelopeKey].(map[string]any)
	if env == nil {
		env = map[string]any{}
	}
	env["type"] = llmTypeChat
	env["route"] = cfg
	root[extraEnvelopeKey] = env
	newExtra, err := json.Marshal(root)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_pool", err)
		return
	}

	updated, err := queries.UpdateLLM(ctx, db.UpdateLLMParams{
		ID:              existing.ID,
		Name:            existing.Name,
		Provider:        existing.Provider,
		ModelName:       existing.ModelName,
		BaseURL:         existing.BaseURL,
		Enabled:         existing.Enabled,
		MaxInputTokens:  existing.MaxInputTokens,
		MaxOutputTokens: existing.MaxOutputTokens,
		Temperature:     existing.Temperature,
		Extra:           newExtra,
		TokenQuota:      existing.TokenQuota,
		ReasoningEffort: existing.ReasoningEffort,
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_pool", err)
		return
	}

	action := "llm_pool.pin"
	summary := fmt.Sprintf("pinned pool %s to %s", updated.Name, cfg.PinnedLLMID)
	if cfg.PinnedLLMID == "" {
		action = "llm_pool.unpin"
		summary = fmt.Sprintf("cleared admin pin on pool %s", updated.Name)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: action, ResourceType: "llm",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: summary,
	})
	writeLLMJSON(w, http.StatusOK, updated)
}

func inferChatPayloadRequirements(rawBody []byte, extraCaps []string) llmgateway.PoolRequestRequirements {
	var payload map[string]any
	_ = json.Unmarshal(rawBody, &payload)
	caps := append([]string(nil), extraCaps...)
	if tools, ok := payload["tools"].([]any); ok && len(tools) > 0 {
		caps = append(caps, "tools")
	}
	if rObj, ok := payload["reasoning"].(map[string]any); ok {
		eff, _ := rObj["effort"].(string)
		if eff != "" && !strings.EqualFold(eff, llmgateway.ReasoningEffortNone) {
			caps = append(caps, "reasoning")
		}
	}
	if strings.Contains(string(rawBody), `"image_url"`) || strings.Contains(string(rawBody), `"input_image"`) {
		caps = append(caps, "vision")
	}
	maxOut := 0
	if v, ok := payload["max_tokens"].(float64); ok && v > 0 {
		maxOut = int(v)
	} else if v, ok := payload["max_completion_tokens"].(float64); ok && v > 0 {
		maxOut = int(v)
	} else if v, ok := payload["max_output_tokens"].(float64); ok && v > 0 {
		maxOut = int(v)
	}
	return llmgateway.PoolRequestRequirements{
		RequireCapabilities:  caps,
		EstimatedInputTokens: int(guardrails.EstimateInputTokens(string(rawBody))),
		MaxOutputTokens:      maxOut,
		SelectorQuery:        llmgateway.ExtractLastUserMessageFromPayload(payload),
	}
}

func prepareMemberChatBody(ctx context.Context, q *db.Queries, rawBody []byte, cand llmgateway.PoolCandidate) ([]byte, string, error) {
	var payload map[string]any
	if err := json.Unmarshal(rawBody, &payload); err != nil {
		return nil, "", errors.New("invalid JSON body")
	}
	upstreamModel, err := upstreamChatModelID(ctx, q, cand.LLM)
	if err != nil {
		return nil, "", err
	}
	payload["model"] = upstreamModel
	if cand.Member.ReasoningEffort != "" {
		eff := cand.Member.ReasoningEffort
		payload["reasoning"] = map[string]any{"effort": eff}
	} else if cand.LLM.ReasoningEffort.Valid && cand.LLM.ReasoningEffort.String != "" {
		eff := cand.LLM.ReasoningEffort.String
		llmgateway.InjectReasoningIfAbsent(payload, &eff)
	}
	b, err := json.Marshal(payload)
	return b, upstreamModel, err
}

func rewriteJSONModelField(body []byte, publicModel string) []byte {
	if publicModel == "" || len(body) == 0 {
		return body
	}
	var obj map[string]any
	if err := json.Unmarshal(body, &obj); err != nil {
		return body
	}
	if _, ok := obj["model"]; ok {
		obj["model"] = publicModel
		if b, err := json.Marshal(obj); err == nil {
			return b
		}
	}
	return body
}

// executePoolChatCompletion runs a non-streaming /v1/chat/completions request
// through a Model Pool, returning the rewritten response body, HTTP status,
// real resolved LLM (for FinOps), and upstream model string.
func executePoolChatCompletion(ctx context.Context, q *db.Queries, poolLLM db.GratiaLLM, rawBody []byte, publicModel string, extraCaps []string) ([]byte, int, db.GratiaLLM, string, error) {
	type callOut struct {
		body          []byte
		status        int
		upstreamModel string
	}
	req := inferChatPayloadRequirements(rawBody, extraCaps)
	out, cand, _, err := llmgateway.ExecutePool(ctx, q, poolLLM, req, func(attemptCtx context.Context, cand llmgateway.PoolCandidate) (callOut, error) {
		upBody, upModel, err := prepareMemberChatBody(attemptCtx, q, rawBody, cand)
		if err != nil {
			return callOut{}, err
		}
		resp, err := forwardChatUpstream(attemptCtx, cand.LLM, upBody)
		if err != nil {
			return callOut{}, err
		}
		defer resp.Body.Close()
		b, readErr := io.ReadAll(resp.Body)
		if readErr != nil {
			return callOut{}, readErr
		}
		if resp.StatusCode >= 400 {
			return callOut{body: b, status: resp.StatusCode, upstreamModel: upModel}, &llmgateway.UpstreamHTTPError{
				StatusCode: resp.StatusCode,
				RetryAfter: llmgateway.ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now()),
				Body:       string(b),
			}
		}
		return callOut{body: b, status: resp.StatusCode, upstreamModel: upModel}, nil
	})
	if err != nil {
		if errors.Is(err, llmgateway.ErrPoolNoHealthyMembers) {
			return nil, http.StatusServiceUnavailable, db.GratiaLLM{}, "", err
		}
		var httpErr *llmgateway.UpstreamHTTPError
		if errors.As(err, &httpErr) && len(out.body) > 0 {
			return out.body, httpErr.StatusCode, cand.LLM, out.upstreamModel, nil
		}
		return nil, http.StatusBadGateway, cand.LLM, out.upstreamModel, err
	}
	if publicModel != "" {
		out.body = rewriteJSONModelField(out.body, publicModel)
	}
	return out.body, out.status, cand.LLM, out.upstreamModel, nil
}

// openPoolChatStream opens a streaming /v1/chat/completions response from a
// Model Pool with failover ONLY before any response headers/chunks are sent.
func openPoolChatStream(ctx context.Context, q *db.Queries, poolLLM db.GratiaLLM, rawBody []byte, extraCaps []string) (*http.Response, db.GratiaLLM, string, error) {
	type streamOut struct {
		resp          *http.Response
		upstreamModel string
	}
	req := inferChatPayloadRequirements(rawBody, extraCaps)
	out, cand, _, err := llmgateway.ExecutePool(ctx, q, poolLLM, req, func(attemptCtx context.Context, cand llmgateway.PoolCandidate) (streamOut, error) {
		upBody, upModel, err := prepareMemberChatBody(attemptCtx, q, rawBody, cand)
		if err != nil {
			return streamOut{}, err
		}
		// Use parent ctx for the live stream body after connect succeeds; attemptCtx bounds connect/headers via http.NewRequestWithContext.
		resp, err := forwardChatUpstream(ctx, cand.LLM, upBody)
		if err != nil {
			return streamOut{}, err
		}
		if resp.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
			resp.Body.Close()
			return streamOut{}, &llmgateway.UpstreamHTTPError{
				StatusCode: resp.StatusCode,
				RetryAfter: llmgateway.ParseRetryAfter(resp.Header.Get("Retry-After"), time.Now()),
				Body:       string(b),
			}
		}
		return streamOut{resp: resp, upstreamModel: upModel}, nil
	})
	if err != nil {
		return nil, cand.LLM, "", err
	}
	return out.resp, cand.LLM, out.upstreamModel, nil
}

func isStatefulResponsesRequest(rawBody []byte) bool {
	var p map[string]any
	if err := json.Unmarshal(rawBody, &p); err != nil {
		return false
	}
	if s, _ := p["previous_response_id"].(string); strings.TrimSpace(s) != "" {
		return true
	}
	if s, _ := p["conversation"].(string); strings.TrimSpace(s) != "" {
		return true
	}
	if b, ok := p["store"].(bool); ok && b {
		return true
	}
	return false
}

// runPoolLLMResponses handles POST /v1/responses targeting a Model Pool.
func runPoolLLMResponses(w http.ResponseWriter, ctx context.Context, start time.Time, userID uuid.UUID, poolLLM db.GratiaLLM, reqBody responses.RequestBody, rawBody []byte) {
	if isStatefulResponsesRequest(rawBody) {
		writeResponsesError(w, http.StatusBadRequest, "stateful /v1/responses requests (previous_response_id, conversation, or store=true) are not supported on model pools")
		return
	}
	norm, body, err := responses.NormalizeRequestBody(rawBody)
	if err != nil {
		writeResponsesError(w, http.StatusBadRequest, err.Error())
		return
	}
	queries := db.New(db.Pool)
	req := inferChatPayloadRequirements(norm, nil)
	preview := responses.InputPreview(body.Input)

	if body.Stream {
		resp, cand, _, err := llmgateway.ExecutePool(ctx, queries, poolLLM, req, func(attemptCtx context.Context, cand llmgateway.PoolCandidate) (*http.Response, error) {
			upBody, _, perr := prepareMemberChatBody(attemptCtx, queries, norm, cand)
			if perr != nil {
				return nil, perr
			}
			r, ferr := forwardResponsesToBifrost(upBody)
			if ferr != nil {
				return nil, ferr
			}
			if r.StatusCode >= 400 {
				b, _ := io.ReadAll(io.LimitReader(r.Body, 64*1024))
				r.Body.Close()
				return nil, &llmgateway.UpstreamHTTPError{
					StatusCode: r.StatusCode,
					RetryAfter: llmgateway.ParseRetryAfter(r.Header.Get("Retry-After"), time.Now()),
					Body:       string(b),
				}
			}
			return r, nil
		})
		if err != nil {
			status := http.StatusBadGateway
			if errors.Is(err, llmgateway.ErrPoolNoHealthyMembers) {
				status = http.StatusServiceUnavailable
			}
			writeResponsesError(w, status, err.Error())
			return
		}
		defer resp.Body.Close()
		tokensIn, tokensOut, err := responses.ForwardBifrostResponsesStream(w, resp.Body)
		if err != nil {
			return
		}
		latency := int(time.Since(start).Milliseconds())
		logResponsesUsage(ctx, userID, cand.LLM, poolLLM.Name, http.StatusOK, tokensIn, tokensOut, latency, true, activityMetadata{
			UserPromptPreview: preview,
		})
		return
	}

	type respOut struct {
		body   []byte
		status int
		header http.Header
	}
	out, cand, _, err := llmgateway.ExecutePool(ctx, queries, poolLLM, req, func(attemptCtx context.Context, cand llmgateway.PoolCandidate) (respOut, error) {
		upBody, _, perr := prepareMemberChatBody(attemptCtx, queries, norm, cand)
		if perr != nil {
			return respOut{}, perr
		}
		r, ferr := forwardResponsesToBifrost(upBody)
		if ferr != nil {
			return respOut{}, ferr
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		if r.StatusCode >= 400 {
			return respOut{body: b, status: r.StatusCode, header: r.Header.Clone()}, &llmgateway.UpstreamHTTPError{
				StatusCode: r.StatusCode,
				RetryAfter: llmgateway.ParseRetryAfter(r.Header.Get("Retry-After"), time.Now()),
				Body:       string(b),
			}
		}
		return respOut{body: b, status: r.StatusCode, header: r.Header.Clone()}, nil
	})
	if err != nil {
		status := http.StatusBadGateway
		if errors.Is(err, llmgateway.ErrPoolNoHealthyMembers) {
			status = http.StatusServiceUnavailable
		}
		writeResponsesError(w, status, err.Error())
		return
	}

	out.body = rewriteJSONModelField(out.body, poolLLM.Name)
	for k, v := range out.header {
		if strings.EqualFold(k, "Content-Length") {
			continue
		}
		for _, vv := range v {
			w.Header().Add(k, vv)
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(out.status)
	_, _ = io.Copy(w, bytes.NewReader(out.body))

	latency := int(time.Since(start).Milliseconds())
	tokensIn, tokensOut := parseResponsesUsage(out.body)
	logResponsesUsage(ctx, userID, cand.LLM, poolLLM.Name, out.status, tokensIn, tokensOut, latency, false, activityMetadata{
		UserPromptPreview: preview,
		ResponsePreview:   responses.OutputPreview(out.body),
	})
}
