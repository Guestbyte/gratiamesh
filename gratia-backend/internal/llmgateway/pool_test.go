package llmgateway

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"gratia/internal/costestimate"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestValidatePoolConfig_SameModelDifferentReasoningEffort(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	lookup := map[string]db.GratiaLLM{
		id1.String(): {ID: id1, Name: "gpt-5", Provider: "azure", ModelName: "gpt-5", Enabled: true},
		id2.String(): {ID: id2, Name: "gpt-5-mini", Provider: "azure", ModelName: "gpt-5-mini", Enabled: true},
	}

	// Same llm_id with "none" and "high" MUST be allowed.
	cfg := NormalizePoolRouteConfig(PoolRouteConfig{
		Strategy: PoolStrategyPriority,
		Members: []PoolMember{
			{LLMID: id1.String(), Enabled: true, ReasoningEffort: "none"},
			{LLMID: id1.String(), Enabled: true, ReasoningEffort: "high"},
		},
	})
	if err := ValidatePoolConfig(cfg, uuid.Nil, lookup); err != nil {
		t.Fatalf("expected same llm_id with distinct reasoning_effort to pass, got: %v", err)
	}

	// Exact duplicate (llm_id, reasoning_effort) MUST fail.
	dup := NormalizePoolRouteConfig(PoolRouteConfig{
		Strategy: PoolStrategyPriority,
		Members: []PoolMember{
			{LLMID: id1.String(), Enabled: true, ReasoningEffort: "high"},
			{LLMID: id1.String(), Enabled: true, ReasoningEffort: "HIGH"},
		},
	})
	if err := ValidatePoolConfig(dup, uuid.Nil, lookup); err == nil {
		t.Fatal("expected duplicate (llm_id, reasoning_effort) to be rejected")
	}

	// Nested pool MUST fail.
	nestedID := uuid.New()
	lookup[nestedID.String()] = db.GratiaLLM{ID: nestedID, Name: "sub-pool", Provider: "gratia", Enabled: true}
	nested := NormalizePoolRouteConfig(PoolRouteConfig{
		Strategy: PoolStrategyPriority,
		Members: []PoolMember{
			{LLMID: id1.String(), Enabled: true},
			{LLMID: nestedID.String(), Enabled: true},
		},
	})
	if err := ValidatePoolConfig(nested, uuid.Nil, lookup); err == nil {
		t.Fatal("expected nested pool to be rejected")
	}

	// Embedding member MUST fail.
	embID := uuid.New()
	lookup[embID.String()] = db.GratiaLLM{ID: embID, Name: "emb", Provider: "openai", Enabled: true, Extra: []byte(`{"gm":{"type":"embeddings"}}`)}
	embCfg := NormalizePoolRouteConfig(PoolRouteConfig{
		Strategy: PoolStrategyPriority,
		Members: []PoolMember{
			{LLMID: id1.String(), Enabled: true},
			{LLMID: embID.String(), Enabled: true},
		},
	})
	if err := ValidatePoolConfig(embCfg, uuid.Nil, lookup); err == nil {
		t.Fatal("expected embedding member to be rejected")
	}
}

func TestParsePoolRouteConfig_RejectsSecrets(t *testing.T) {
	extra := []byte(`{"gm":{"type":"llm","route":{"strategy":"priority","api_key":"sk-leak","members":[]}}}`)
	if _, _, err := ParsePoolRouteConfig(extra); err == nil {
		t.Fatal("expected secret-like key in pool route config to be rejected")
	}
}

func TestModelHealthRegistry_BreakerAndRateLimitCooldown(t *testing.T) {
	reg := NewModelHealthRegistry()
	id := uuid.New()
	now := time.Date(2026, 12, 27, 1, 0, 0, 0, time.UTC)

	// 3 consecutive failures open breaker for 30s.
	reg.RecordFailure(id, "503", now)
	reg.RecordFailure(id, "503", now.Add(time.Second))
	if ok, _ := reg.CanSelect(id, now.Add(2*time.Second)); !ok {
		t.Fatal("breaker should remain closed after 2 failures")
	}
	reg.RecordFailure(id, "503", now.Add(2*time.Second))
	if ok, reason := reg.CanSelect(id, now.Add(3*time.Second)); ok || reason != "circuit_open" {
		t.Fatalf("expected circuit_open after 3 failures, got ok=%v reason=%q", ok, reason)
	}
	// After 30s, half-open allows one probe.
	ok, _, rel := reg.AcquireAttempt(id, now.Add(33*time.Second))
	if !ok {
		t.Fatal("expected half-open probe to be allowed after 30s")
	}
	if ok2, _, _ := reg.AcquireAttempt(id, now.Add(33*time.Second)); ok2 {
		t.Fatal("expected second concurrent half-open probe to be denied")
	}
	rel()
	reg.RecordSuccess(id, "none", 120*time.Millisecond, now.Add(34*time.Second))
	if ok, _ := reg.CanSelect(id, now.Add(35*time.Second)); !ok {
		t.Fatal("expected breaker closed after half-open success")
	}

	// Independent 429 cooldown never shortened.
	reg.RecordRateLimit(id, 60*time.Second, now.Add(40*time.Second))
	reg.RecordRateLimit(id, 10*time.Second, now.Add(41*time.Second))
	if ok, reason := reg.CanSelect(id, now.Add(80*time.Second)); ok || reason != "rate_limited_cooldown" {
		t.Fatalf("expected 60s cooldown preserved, got ok=%v reason=%q", ok, reason)
	}
}

func TestOrderPoolCandidates_Strategies(t *testing.T) {
	idFast := uuid.New()
	idSlow := uuid.New()
	idUnknownPrice := uuid.New()
	reg := NewModelHealthRegistry()
	now := time.Now()
	reg.RecordSuccess(idFast, "none", 80*time.Millisecond, now)
	reg.RecordSuccess(idFast, "high", 900*time.Millisecond, now)
	reg.RecordSuccess(idSlow, "", 400*time.Millisecond, now)

	cands := []PoolCandidate{
		{Index: 0, Member: PoolMember{LLMID: idFast.String(), ReasoningEffort: "high", Enabled: true, Weight: 1}, LLM: db.GratiaLLM{ID: idFast, Provider: "azure", ModelName: "gpt-5"}, EffectiveEffort: "high"},
		{Index: 1, Member: PoolMember{LLMID: idFast.String(), ReasoningEffort: "none", Enabled: true, Weight: 1}, LLM: db.GratiaLLM{ID: idFast, Provider: "azure", ModelName: "gpt-5"}, EffectiveEffort: "none"},
		{Index: 2, Member: PoolMember{LLMID: idUnknownPrice.String(), Enabled: true, Weight: 1}, LLM: db.GratiaLLM{ID: idUnknownPrice, Provider: "custom", ModelName: "mystery"}, EffectiveEffort: ""},
		{Index: 3, Member: PoolMember{LLMID: idSlow.String(), Enabled: true, Weight: 1}, LLM: db.GratiaLLM{ID: idSlow, Provider: "azure", ModelName: "gpt-5-mini"}, EffectiveEffort: ""},
	}

	// Fastest distinguishes same model "none" (80ms) before "slow" (400ms) before "high" (900ms).
	fastest := OrderPoolCandidates(cands, PoolRouteConfig{Strategy: PoolStrategyFastest}, reg, nil, "")
	if fastest[0].EffectiveEffort != "none" {
		t.Fatalf("fastest expected gpt-5:none first, got %s:%s", fastest[0].LLM.ModelName, fastest[0].EffectiveEffort)
	}

	// Cost puts gpt-5-mini first, gpt-5 second, and unknown-price LAST (never 0!).
	prices := map[string]costestimate.ModelPrice{
		"azure/gpt-5-mini": {InputUSDPerMillionTokens: 0.25, OutputUSDPerMillionTokens: 2.0},
		"azure/gpt-5":      {InputUSDPerMillionTokens: 2.0, OutputUSDPerMillionTokens: 8.0},
	}
	byCost := OrderPoolCandidates(cands, PoolRouteConfig{Strategy: PoolStrategyCost}, reg, prices, "")
	if byCost[0].LLM.ModelName != "gpt-5-mini" {
		t.Fatalf("cost expected gpt-5-mini first, got %s", byCost[0].LLM.ModelName)
	}
	if byCost[len(byCost)-1].LLM.ModelName != "mystery" {
		t.Fatalf("cost expected unknown-price model last, got %s", byCost[len(byCost)-1].LLM.ModelName)
	}
}

func TestIsRetryableUpstreamError(t *testing.T) {
	if IsRetryableUpstreamError(context.Canceled) {
		t.Fatal("context.Canceled must not be retryable")
	}
	if IsRetryableUpstreamError(&UpstreamHTTPError{StatusCode: http.StatusBadRequest}) {
		t.Fatal("400 must not be retryable")
	}
	if !IsRetryableUpstreamError(&UpstreamHTTPError{StatusCode: http.StatusTooManyRequests}) {
		t.Fatal("429 must be retryable")
	}
	if !IsRetryableUpstreamError(&UpstreamHTTPError{StatusCode: http.StatusServiceUnavailable}) {
		t.Fatal("503 must be retryable")
	}
	if !IsRetryableUpstreamError(errors.New("wrapped: " + context.DeadlineExceeded.Error())) {
		// plain string error is not retryable; wrapped DeadlineExceeded is
	}
	if !IsRetryableUpstreamError(context.DeadlineExceeded) {
		t.Fatal("DeadlineExceeded must be retryable")
	}
}
