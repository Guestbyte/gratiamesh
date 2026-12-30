package llmgateway

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"gratia/internal/costestimate"
	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
)

// PoolRequestRequirements captures per-request hard filter constraints.
type PoolRequestRequirements struct {
	RequireCapabilities   []string
	EstimatedInputTokens  int
	MaxOutputTokens       int
	SimulatedFailedLLMIDs map[string]bool
	SkipQuotaCheck        bool
	SelectorQuery         string
	SelectorCall          PoolSelectorFunc
}

// PoolCandidate is an eligible member ready to be ordered and called.
type PoolCandidate struct {
	Member          PoolMember
	LLM             db.GratiaLLM
	Index           int
	EffectiveEffort string
}

// PoolMemberEval is the diagnostic evaluation of one member (for health & simulation).
type PoolMemberEval struct {
	LLMID           string              `json:"llm_id"`
	Name            string              `json:"name"`
	Provider        string              `json:"provider"`
	ModelName       string              `json:"model_name"`
	ReasoningEffort string              `json:"reasoning_effort,omitempty"`
	Description     string              `json:"description,omitempty"`
	Enabled         bool                `json:"enabled"`
	Weight          int                 `json:"weight"`
	Region          string              `json:"region,omitempty"`
	Capabilities    map[string]bool     `json:"capabilities,omitempty"`
	Eligible        bool                `json:"eligible"`
	ExcludeReason   string              `json:"exclude_reason,omitempty"`
	Health          ModelHealthSnapshot `json:"health"`
}

// PoolAttemptTrace records one upstream attempt inside a pool execution.
type PoolAttemptTrace struct {
	LLMID           string `json:"llm_id"`
	ModelName       string `json:"model_name"`
	Provider        string `json:"provider"`
	ReasoningEffort string `json:"reasoning_effort,omitempty"`
	Status          string `json:"status"` // ok | failed | skipped
	Reason          string `json:"reason,omitempty"`
	LatencyMs       int64  `json:"latency_ms,omitempty"`
}

// PoolRouteTrace records how a pool request was resolved for FinOps & audit/runs.
type PoolRouteTrace struct {
	RequestedModel   string             `json:"requested_model"`
	RouteID          uuid.UUID          `json:"route_id"`
	ResolvedLLMID    uuid.UUID          `json:"resolved_llm_id"`
	ResolvedModel    string             `json:"resolved_model"`
	ResolvedProvider string             `json:"resolved_provider"`
	ReasoningEffort  string             `json:"reasoning_effort,omitempty"`
	Strategy         string             `json:"strategy"`
	RouteReason      string             `json:"route_reason"`
	Selector         *PoolSelectorTrace `json:"selector,omitempty"`
	Attempts         []PoolAttemptTrace `json:"attempts,omitempty"`
}

// PoolHealthReport is returned by GET /api/v1/llm/{id}/pool/health.
type PoolHealthReport struct {
	PoolID       string           `json:"pool_id"`
	PoolName     string           `json:"pool_name"`
	Strategy     string           `json:"strategy"`
	PinnedLLMID  string           `json:"pinned_llm_id,omitempty"`
	HealthyCount int              `json:"healthy_count"`
	TotalCount   int              `json:"total_count"`
	Status       string           `json:"status"` // healthy | degraded | down
	Members      []PoolMemberEval `json:"members"`
}

// PoolSimulationResult is returned by POST /api/v1/llm/{id}/pool/simulate.
type PoolSimulationResult struct {
	PoolID        string           `json:"pool_id"`
	PoolName      string           `json:"pool_name"`
	Strategy      string           `json:"strategy"`
	PinnedLLMID   string           `json:"pinned_llm_id,omitempty"`
	MaxAttempts   int              `json:"max_attempts"`
	SelectedOrder []PoolMemberEval   `json:"selected_order"`
	Members       []PoolMemberEval   `json:"members"`
	Selector      *PoolSelectorTrace `json:"selector,omitempty"`
	WouldFail     bool             `json:"would_fail"`
	FailureReason string           `json:"failure_reason,omitempty"`
}

type poolAffinityKey struct{}

// PoolRunAffinity keeps sticky_per_run member selection across turns of one agent run.
type PoolRunAffinity struct {
	mu          sync.Mutex
	selectedKey map[uuid.UUID]string // poolID -> MemberKey
}

// WithPoolRunAffinity attaches a run-scoped sticky affinity map to ctx.
func WithPoolRunAffinity(ctx context.Context) context.Context {
	if _, ok := ctx.Value(poolAffinityKey{}).(*PoolRunAffinity); ok {
		return ctx
	}
	return context.WithValue(ctx, poolAffinityKey{}, &PoolRunAffinity{
		selectedKey: make(map[uuid.UUID]string),
	})
}

func (a *PoolRunAffinity) Get(poolID uuid.UUID) string {
	if a == nil {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.selectedKey[poolID]
}

func (a *PoolRunAffinity) Set(poolID uuid.UUID, key string) {
	if a == nil || key == "" {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.selectedKey[poolID] = key
}

func poolAffinityFromContext(ctx context.Context) *PoolRunAffinity {
	a, _ := ctx.Value(poolAffinityKey{}).(*PoolRunAffinity)
	return a
}

// EvaluatePoolMembers applies all Phase 1 hard filters (never bypassed on fallback).
func EvaluatePoolMembers(
	ctx context.Context,
	q *db.Queries,
	poolLLM db.GratiaLLM,
	cfg PoolRouteConfig,
	req PoolRequestRequirements,
	health *ModelHealthRegistry,
	now time.Time,
) ([]PoolCandidate, []PoolMemberEval, map[string]costestimate.ModelPrice, error) {
	if health == nil {
		health = DefaultModelHealth
	}
	if !poolLLM.Enabled {
		return nil, nil, nil, fmt.Errorf("model pool %q is disabled", poolLLM.Name)
	}

	reqCaps := make(map[string]struct{})
	for _, c := range cfg.RequireCapabilities {
		if nc := strings.ToLower(strings.TrimSpace(c)); nc != "" {
			reqCaps[nc] = struct{}{}
		}
	}
	for _, c := range req.RequireCapabilities {
		if nc := strings.ToLower(strings.TrimSpace(c)); nc != "" {
			reqCaps[nc] = struct{}{}
		}
	}
	allowedReg := make(map[string]struct{}, len(cfg.AllowedRegions))
	for _, r := range cfg.AllowedRegions {
		if nr := llmutil.NormalizeRegion(r); nr != "" {
			allowedReg[nr] = struct{}{}
		}
	}
	if q != nil {
		if instRegions, rerr := q.GetAllowedLLMRegions(ctx); rerr == nil {
			normInst := llmutil.NormalizeRegions(instRegions)
			if len(normInst) > 0 {
				instSet := make(map[string]struct{}, len(normInst))
				for _, r := range normInst {
					instSet[r] = struct{}{}
				}
				if len(allowedReg) == 0 {
					allowedReg = instSet
				} else {
					for r := range allowedReg {
						if _, ok := instSet[r]; !ok {
							delete(allowedReg, r)
						}
					}
					if len(allowedReg) == 0 {
						// Sentinel: pool and instance allowed_regions are disjoint -> allow none.
						allowedReg["__none__"] = struct{}{}
					}
				}
			}
		}
	}
	provRegionCache := make(map[string]string)

	var prices map[string]costestimate.ModelPrice
	if q != nil && cfg.Strategy == PoolStrategyCost {
		if settings, err := q.GetAppSettings(ctx); err == nil && len(settings.ModelPrices) > 0 {
			_ = json.Unmarshal(settings.ModelPrices, &prices)
		}
	}

	rowCache := make(map[uuid.UUID]db.GratiaLLM, len(cfg.Members))
	evals := make([]PoolMemberEval, 0, len(cfg.Members))
	eligible := make([]PoolCandidate, 0, len(cfg.Members))

	for i, m := range cfg.Members {
		ev := PoolMemberEval{
			LLMID:           m.LLMID,
			ReasoningEffort: m.ReasoningEffort,
			Description:     m.Description,
			Enabled:         m.Enabled,
			Weight:          m.Weight,
		}
		id, err := uuid.Parse(m.LLMID)
		if err != nil {
			ev.ExcludeReason = "invalid_llm_id"
			evals = append(evals, ev)
			continue
		}

		row, cached := rowCache[id]
		if !cached && q != nil {
			loaded, lerr := q.GetLLMByID(ctx, id)
			if lerr == nil {
				row = loaded
				rowCache[id] = row
				cached = true
			}
		}
		if !cached {
			ev.ExcludeReason = "llm_not_found"
			evals = append(evals, ev)
			continue
		}

		ev.Name = row.Name
		ev.Provider = row.Provider
		ev.ModelName = EffectiveModelName(row.ModelName, row.Name)
		provReg, seenProv := provRegionCache[row.Provider]
		if !seenProv && q != nil {
			if p, perr := q.GetLLMProviderByName(ctx, BifrostProviderName(row.Provider)); perr == nil && p.Region.Valid {
				provReg = p.Region.String
			}
			provRegionCache[row.Provider] = provReg
		}
		ev.Region = llmutil.EffectiveRegion(row.Extra, provReg)
		ev.Capabilities = llmutil.CapabilitiesFromExtra(row.Extra)
		effEffort := m.ReasoningEffort
		if effEffort == "" && row.ReasoningEffort.Valid {
			effEffort = strings.TrimSpace(row.ReasoningEffort.String)
		}
		ev.Health = health.Snapshot(row.ID, effEffort, now)

		// Admin pin: ONLY the pinned member may be selected (fail-closed if ineligible).
		if cfg.PinnedLLMID != "" {
			if row.ID.String() != cfg.PinnedLLMID || (cfg.PinnedEffort != "" && cfg.PinnedEffort != m.ReasoningEffort) {
				ev.ExcludeReason = "not_pinned"
				evals = append(evals, ev)
				continue
			}
		}
		if !m.Enabled {
			ev.ExcludeReason = "member_paused"
			evals = append(evals, ev)
			continue
		}
		if !row.Enabled {
			ev.ExcludeReason = "model_disabled"
			evals = append(evals, ev)
			continue
		}
		if IsPoolLLM(row) || llmutil.IsEmbedding(row.Extra) || llmutil.IsDecisions(row.Extra) {
			ev.ExcludeReason = "incompatible_model_type"
			evals = append(evals, ev)
			continue
		}
		if len(allowedReg) > 0 {
			if ev.Region == "" {
				ev.ExcludeReason = "region_unknown"
				evals = append(evals, ev)
				continue
			}
			if _, ok := allowedReg[ev.Region]; !ok {
				ev.ExcludeReason = "region_not_allowed"
				evals = append(evals, ev)
				continue
			}
		}
		if missingCap := firstMissingCapability(ev.Capabilities, reqCaps); missingCap != "" {
			ev.ExcludeReason = "missing_capability:" + missingCap
			evals = append(evals, ev)
			continue
		}
		if req.EstimatedInputTokens > 0 && row.MaxInputTokens.Valid && row.MaxInputTokens.Int32 > 0 && req.EstimatedInputTokens > int(row.MaxInputTokens.Int32) {
			ev.ExcludeReason = "exceeds_max_input_tokens"
			evals = append(evals, ev)
			continue
		}
		if req.MaxOutputTokens > 0 && row.MaxOutputTokens.Valid && row.MaxOutputTokens.Int32 > 0 && req.MaxOutputTokens > int(row.MaxOutputTokens.Int32) {
			ev.ExcludeReason = "exceeds_max_output_tokens"
			evals = append(evals, ev)
			continue
		}
		if req.SimulatedFailedLLMIDs != nil && (req.SimulatedFailedLLMIDs[row.ID.String()] || req.SimulatedFailedLLMIDs[m.MemberKey()]) {
			ev.ExcludeReason = "simulated_failure"
			evals = append(evals, ev)
			continue
		}
		if ok, reason := health.CanSelect(row.ID, now); !ok {
			ev.ExcludeReason = reason
			evals = append(evals, ev)
			continue
		}
		// Check ONLY candidate model token quota (never user/agent quota).
		if !req.SkipQuotaCheck && q != nil && len(row.TokenQuota) > 2 {
			d, qerr := guardrails.EvaluateTokenQuotas(ctx, q, guardrails.Subjects{
				LLMID: uuid.NullUUID{UUID: row.ID, Valid: true},
			}, now.UTC(), int64(req.EstimatedInputTokens))
			if qerr == nil && !d.Allow {
				ev.ExcludeReason = "model_quota_exceeded"
				evals = append(evals, ev)
				continue
			}
		}

		ev.Eligible = true
		evals = append(evals, ev)
		eligible = append(eligible, PoolCandidate{
			Member:          m,
			LLM:             row,
			Index:           i,
			EffectiveEffort: effEffort,
		})
	}

	return eligible, evals, prices, nil
}

func firstMissingCapability(declared map[string]bool, required map[string]struct{}) string {
	if len(required) == 0 {
		return ""
	}
	keys := make([]string, 0, len(required))
	for k := range required {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if !declared[k] {
			return k
		}
	}
	return ""
}

// OrderPoolCandidates sorts eligible candidates by strategy (plus optional sticky affinity).
func OrderPoolCandidates(
	eligible []PoolCandidate,
	cfg PoolRouteConfig,
	health *ModelHealthRegistry,
	prices map[string]costestimate.ModelPrice,
	affinityKey string,
) []PoolCandidate {
	if len(eligible) <= 1 {
		out := make([]PoolCandidate, len(eligible))
		copy(out, eligible)
		return out
	}
	if health == nil {
		health = DefaultModelHealth
	}

	rest := make([]PoolCandidate, 0, len(eligible))
	var sticky *PoolCandidate
	if cfg.IsStickyPerRun() && affinityKey != "" {
		for i := range eligible {
			if eligible[i].Member.MemberKey() == affinityKey {
				c := eligible[i]
				sticky = &c
				continue
			}
			rest = append(rest, eligible[i])
		}
	} else {
		rest = append(rest, eligible...)
	}

	switch cfg.Strategy {
	case PoolStrategyWeighted:
		rest = weightedShuffle(rest)
	case PoolStrategyFastest:
		sort.SliceStable(rest, func(i, j int) bool {
			si := health.FastestScore(rest[i].LLM.ID, rest[i].EffectiveEffort)
			sj := health.FastestScore(rest[j].LLM.ID, rest[j].EffectiveEffort)
			if si != sj {
				return si < sj
			}
			return rest[i].Index < rest[j].Index
		})
	case PoolStrategyCost:
		sort.SliceStable(rest, func(i, j int) bool {
			ci, oki := candidateUnitCost(rest[i].LLM, prices)
			cj, okj := candidateUnitCost(rest[j].LLM, prices)
			if oki != okj {
				return oki // known price always beats unknown price (never treat unknown as 0)
			}
			if ci != cj {
				return ci < cj
			}
			return rest[i].Index < rest[j].Index
		})
	default: // priority
		sort.SliceStable(rest, func(i, j int) bool {
			return rest[i].Index < rest[j].Index
		})
	}

	if sticky != nil {
		return append([]PoolCandidate{*sticky}, rest...)
	}
	return rest
}

func candidateUnitCost(llm db.GratiaLLM, prices map[string]costestimate.ModelPrice) (float64, bool) {
	if len(prices) == 0 {
		return math.Inf(1), false
	}
	model := EffectiveModelName(llm.ModelName, llm.Name)
	p, ok := costestimate.Lookup(prices, llm.Provider, model)
	if !ok {
		return math.Inf(1), false
	}
	// Blended cost per 1M tokens (weighted toward output tokens).
	return p.Cost(1_000_000, 3_000_000), true
}

func weightedShuffle(in []PoolCandidate) []PoolCandidate {
	rem := make([]PoolCandidate, len(in))
	copy(rem, in)
	out := make([]PoolCandidate, 0, len(in))
	for len(rem) > 0 {
		total := 0
		for _, c := range rem {
			w := c.Member.Weight
			if w < 1 {
				w = 1
			}
			total += w
		}
		pick := rand.IntN(total)
		acc := 0
		chosen := 0
		for i, c := range rem {
			w := c.Member.Weight
			if w < 1 {
				w = 1
			}
			acc += w
			if pick < acc {
				chosen = i
				break
			}
		}
		out = append(out, rem[chosen])
		rem = append(rem[:chosen], rem[chosen+1:]...)
	}
	return out
}

// ExecutePool runs fn against ordered pool candidates with bounded timeouts,
// per-model circuit breakers, 429 Retry-After cooldowns, sticky affinity, and
// FinOps resolution recording.
func ExecutePool[T any](
	ctx context.Context,
	q *db.Queries,
	poolLLM db.GratiaLLM,
	req PoolRequestRequirements,
	fn func(attemptCtx context.Context, cand PoolCandidate) (T, error),
) (T, PoolCandidate, PoolRouteTrace, error) {
	var zero T
	cfg, ok, err := ParsePoolRouteConfig(poolLLM.Extra)
	if err != nil || !ok {
		return zero, PoolCandidate{}, PoolRouteTrace{}, fmt.Errorf("invalid model pool %q configuration", poolLLM.Name)
	}

	health := DefaultModelHealth
	now := time.Now()
	eligible, _, prices, err := EvaluatePoolMembers(ctx, q, poolLLM, cfg, req, health, now)
	if err != nil {
		return zero, PoolCandidate{}, PoolRouteTrace{}, err
	}

	trace := PoolRouteTrace{
		RequestedModel: poolLLM.Name,
		RouteID:        poolLLM.ID,
		Strategy:       cfg.Strategy,
	}
	if len(eligible) == 0 {
		trace.RouteReason = "no_eligible_members"
		RecordPoolResolution(ctx, trace)
		return zero, PoolCandidate{}, trace, fmt.Errorf("%w: %s", ErrPoolNoHealthyMembers, poolLLM.Name)
	}

	affinity := poolAffinityFromContext(ctx)
	affinityKey := affinity.Get(poolLLM.ID)
	var ordered []PoolCandidate
	if cfg.Strategy == PoolStrategyAuto && cfg.PinnedLLMID == "" {
		hasSticky := false
		if cfg.IsStickyPerRun() && affinityKey != "" {
			for _, c := range eligible {
				if c.Member.MemberKey() == affinityKey {
					hasSticky = true
					break
				}
			}
		}
		if hasSticky {
			ordered = OrderPoolCandidates(eligible, cfg, health, prices, affinityKey)
			trace.Selector = &PoolSelectorTrace{SelectorLLMID: cfg.SelectorLLMID, Skipped: true, Reason: "sticky_affinity"}
		} else {
			var selTrace *PoolSelectorTrace
			ordered, selTrace = selectAutoCandidate(ctx, q, poolLLM, cfg, eligible, req)
			trace.Selector = selTrace
		}
	} else {
		ordered = OrderPoolCandidates(eligible, cfg, health, prices, affinityKey)
	}

	// Total timeout bounded by both pool config and any existing parent deadline.
	totalCtx := ctx
	var totalCancel context.CancelFunc
	totalDur := time.Duration(cfg.TotalTimeoutMs) * time.Millisecond
	if dl, hasDL := ctx.Deadline(); !hasDL || time.Until(dl) > totalDur {
		totalCtx, totalCancel = context.WithTimeout(ctx, totalDur)
		defer totalCancel()
	}

	maxAttempts := cfg.MaxAttempts
	if maxAttempts > len(ordered) {
		maxAttempts = len(ordered)
	}
	attemptDur := time.Duration(cfg.AttemptTimeoutMs) * time.Millisecond

	var lastErr error
	attemptsUsed := 0
	for _, cand := range ordered {
		if attemptsUsed >= maxAttempts {
			break
		}
		if totalCtx.Err() != nil {
			lastErr = totalCtx.Err()
			break
		}

		// Re-check health & acquire attempt slot (half-open probe + inflight).
		allowed, skipReason, release := health.AcquireAttempt(cand.LLM.ID, time.Now())
		if !allowed {
			trace.Attempts = append(trace.Attempts, PoolAttemptTrace{
				LLMID:           cand.LLM.ID.String(),
				ModelName:       EffectiveModelName(cand.LLM.ModelName, cand.LLM.Name),
				Provider:        cand.LLM.Provider,
				ReasoningEffort: cand.Member.ReasoningEffort,
				Status:          "skipped",
				Reason:          skipReason,
			})
			continue
		}

		attemptsUsed++
		attemptCtx, attemptCancel := context.WithTimeout(WithPoolAttempt(totalCtx), attemptDur)
		t0 := time.Now()
		res, callErr := fn(attemptCtx, cand)
		elapsed := time.Since(t0)
		attemptCancel()
		release()

		if callErr == nil {
			health.RecordSuccess(cand.LLM.ID, cand.EffectiveEffort, elapsed, time.Now())
			if cfg.IsStickyPerRun() {
				affinity.Set(poolLLM.ID, cand.Member.MemberKey())
			}
			trace.ResolvedLLMID = cand.LLM.ID
			trace.ResolvedModel = EffectiveModelName(cand.LLM.ModelName, cand.LLM.Name)
			trace.ResolvedProvider = cand.LLM.Provider
			trace.ReasoningEffort = cand.Member.ReasoningEffort
			if attemptsUsed == 1 {
				if cfg.PinnedLLMID != "" {
					trace.RouteReason = "pinned"
				} else if trace.Selector != nil && trace.Selector.Fallback && trace.Selector.FallbackReason != "" {
					trace.RouteReason = "auto_fallback:" + trace.Selector.FallbackReason
				} else {
					trace.RouteReason = cfg.Strategy
				}
			} else {
				trace.RouteReason = fmt.Sprintf("fallback_after_%d_failures", attemptsUsed-1)
			}
			trace.Attempts = append(trace.Attempts, PoolAttemptTrace{
				LLMID:           cand.LLM.ID.String(),
				ModelName:       trace.ResolvedModel,
				Provider:        cand.LLM.Provider,
				ReasoningEffort: cand.Member.ReasoningEffort,
				Status:          "ok",
				LatencyMs:       elapsed.Milliseconds(),
			})
			RecordPoolResolution(ctx, trace)
			return res, cand, trace, nil
		}

		reason := UpstreamErrorReason(callErr)
		trace.Attempts = append(trace.Attempts, PoolAttemptTrace{
			LLMID:           cand.LLM.ID.String(),
			ModelName:       EffectiveModelName(cand.LLM.ModelName, cand.LLM.Name),
			Provider:        cand.LLM.Provider,
			ReasoningEffort: cand.Member.ReasoningEffort,
			Status:          "failed",
			Reason:          reason,
			LatencyMs:       elapsed.Milliseconds(),
		})
		lastErr = callErr

		if !IsRetryableUpstreamError(callErr) {
			trace.RouteReason = "non_retryable:" + reason
			RecordPoolResolution(ctx, trace)
			return zero, cand, trace, callErr
		}

		var httpErr *UpstreamHTTPError
		if errors.As(callErr, &httpErr) && httpErr.StatusCode == http.StatusTooManyRequests {
			health.RecordRateLimit(cand.LLM.ID, httpErr.RetryAfter, time.Now())
		} else {
			health.RecordFailure(cand.LLM.ID, reason, time.Now())
		}
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("%w: %s", ErrPoolNoHealthyMembers, poolLLM.Name)
	}
	trace.RouteReason = "exhausted"
	RecordPoolResolution(ctx, trace)
	return zero, PoolCandidate{}, trace, lastErr
}

// PoolHealthSummary builds live health status for a pool (used by UI and CLI).
func PoolHealthSummary(ctx context.Context, q *db.Queries, poolLLM db.GratiaLLM, health *ModelHealthRegistry, now time.Time) (PoolHealthReport, error) {
	cfg, ok, err := ParsePoolRouteConfig(poolLLM.Extra)
	if err != nil || !ok {
		return PoolHealthReport{}, fmt.Errorf("not a valid model pool")
	}
	_, evals, _, err := EvaluatePoolMembers(ctx, q, poolLLM, cfg, PoolRequestRequirements{SkipQuotaCheck: true}, health, now)
	if err != nil {
		return PoolHealthReport{}, err
	}
	healthy := 0
	for _, ev := range evals {
		if ev.Enabled && ev.Health.Healthy && ev.ExcludeReason != "model_disabled" && ev.ExcludeReason != "llm_not_found" {
			healthy++
		}
	}
	status := "healthy"
	if healthy == 0 {
		status = "down"
	} else if healthy < len(evals) {
		status = "degraded"
	}
	return PoolHealthReport{
		PoolID:       poolLLM.ID.String(),
		PoolName:     poolLLM.Name,
		Strategy:     cfg.Strategy,
		PinnedLLMID:  cfg.PinnedLLMID,
		HealthyCount: healthy,
		TotalCount:   len(evals),
		Status:       status,
		Members:      evals,
	}, nil
}

// SimulatePool performs a zero-token dry-run of pool filtering and ordering.
func SimulatePool(ctx context.Context, q *db.Queries, poolLLM db.GratiaLLM, req PoolRequestRequirements, health *ModelHealthRegistry, now time.Time) (PoolSimulationResult, error) {
	cfg, ok, err := ParsePoolRouteConfig(poolLLM.Extra)
	if err != nil || !ok {
		return PoolSimulationResult{}, fmt.Errorf("not a valid model pool")
	}
	eligible, evals, prices, err := EvaluatePoolMembers(ctx, q, poolLLM, cfg, req, health, now)
	if err != nil {
		return PoolSimulationResult{}, err
	}
	var ordered []PoolCandidate
	var selTrace *PoolSelectorTrace
	if cfg.Strategy == PoolStrategyAuto && cfg.PinnedLLMID == "" && strings.TrimSpace(req.SelectorQuery) != "" {
		ordered, selTrace = selectAutoCandidate(ctx, q, poolLLM, cfg, eligible, req)
	} else {
		ordered = OrderPoolCandidates(eligible, cfg, health, prices, "")
	}
	evalByKey := make(map[string]PoolMemberEval, len(evals))
	for _, ev := range evals {
		evalByKey[ev.LLMID+"|"+ev.ReasoningEffort] = ev
	}
	limit := cfg.MaxAttempts
	if limit > len(ordered) {
		limit = len(ordered)
	}
	selected := make([]PoolMemberEval, 0, limit)
	for i := 0; i < limit; i++ {
		if ev, ok := evalByKey[ordered[i].Member.MemberKey()]; ok {
			selected = append(selected, ev)
		}
	}
	res := PoolSimulationResult{
		PoolID:        poolLLM.ID.String(),
		PoolName:      poolLLM.Name,
		Strategy:      cfg.Strategy,
		PinnedLLMID:   cfg.PinnedLLMID,
		MaxAttempts:   cfg.MaxAttempts,
		SelectedOrder: selected,
		Members:       evals,
		Selector:      selTrace,
	}
	if len(selected) == 0 {
		res.WouldFail = true
		res.FailureReason = "503: no eligible healthy members match the pool filters"
	}
	return res, nil
}
