package llmgateway

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

func TestValidatePoolConfig_AutoStrategy(t *testing.T) {
	id1 := uuid.New()
	id2 := uuid.New()
	selID := uuid.New()
	embID := uuid.New()
	poolID := uuid.New()
	otherPoolID := uuid.New()
	lookup := map[string]db.GratiaLLM{
		id1.String():         {ID: id1, Name: "fast-mini", Provider: "azure", ModelName: "fast-mini", Enabled: true},
		id2.String():         {ID: id2, Name: "strong-pro", Provider: "azure", ModelName: "strong-pro", Enabled: true},
		selID.String():       {ID: selID, Name: "router-nano", Provider: "azure", ModelName: "router-nano", Enabled: true},
		embID.String():       {ID: embID, Name: "emb", Provider: "openai", Enabled: true, Extra: []byte(`{"gm":{"type":"embeddings"}}`)},
		otherPoolID.String(): {ID: otherPoolID, Name: "other-pool", Provider: "gratia", Enabled: true},
	}

	// Valid auto pool defaults timeout to 800ms.
	cfg := NormalizePoolRouteConfig(PoolRouteConfig{
		Strategy:      PoolStrategyAuto,
		SelectorLLMID: selID.String(),
		Members: []PoolMember{
			{LLMID: id1.String(), Enabled: true, Description: "Simple FAQ"},
			{LLMID: id2.String(), Enabled: true, Description: "Complex SQL and code"},
		},
	})
	if cfg.SelectorTimeoutMs != DefaultPoolSelectorTimeoutMs {
		t.Fatalf("expected default selector_timeout_ms=%d, got %d", DefaultPoolSelectorTimeoutMs, cfg.SelectorTimeoutMs)
	}
	if err := ValidatePoolConfig(cfg, poolID, lookup); err != nil {
		t.Fatalf("expected valid auto pool, got: %v", err)
	}

	// Missing selector_llm_id must fail.
	missing := cfg
	missing.SelectorLLMID = ""
	if err := ValidatePoolConfig(missing, poolID, lookup); err == nil {
		t.Fatal("expected error when selector_llm_id is missing")
	}

	// Selector cannot be a pool, embedding, or self.
	for _, bad := range []string{otherPoolID.String(), embID.String(), poolID.String()} {
		c := cfg
		c.SelectorLLMID = bad
		if err := ValidatePoolConfig(c, poolID, lookup); err == nil {
			t.Fatalf("expected selector %s to be rejected", bad)
		}
	}

	// Timeout out of range must fail.
	badTimeout := cfg
	badTimeout.SelectorTimeoutMs = 50
	if err := ValidatePoolConfig(badTimeout, poolID, lookup); err == nil {
		t.Fatal("expected selector_timeout_ms=50 to be rejected")
	}

	// PoolMemberLLMRefs must include selector_llm_id.
	extra, _ := json.Marshal(map[string]any{"gm": map[string]any{"type": "llm", "route": cfg}})
	refs := PoolMemberLLMRefs(extra)
	foundSel := false
	for _, r := range refs {
		if r == selID {
			foundSel = true
		}
	}
	if !foundSel {
		t.Fatalf("expected PoolMemberLLMRefs to include selector_llm_id %s, got %v", selID, refs)
	}
}

func makeTestCandidates() []PoolCandidate {
	id1, id2, id3 := uuid.New(), uuid.New(), uuid.New()
	return []PoolCandidate{
		{Index: 0, Member: PoolMember{LLMID: id1.String(), Enabled: true, Description: "Fast simple FAQ"}, LLM: db.GratiaLLM{ID: id1, Name: "fast-mini", ModelName: "fast-mini", Provider: "azure"}},
		{Index: 1, Member: PoolMember{LLMID: id2.String(), Enabled: true, Description: "Complex SQL and code"}, LLM: db.GratiaLLM{ID: id2, Name: "strong-pro", ModelName: "strong-pro", Provider: "azure"}},
		{Index: 2, Member: PoolMember{LLMID: id3.String(), Enabled: true, Description: "Backup general"}, LLM: db.GratiaLLM{ID: id3, Name: "backup-std", ModelName: "backup-std", Provider: "openai"}},
	}
}

func TestSelectAutoCandidate_ValidChoice(t *testing.T) {
	cands := makeTestCandidates()
	cfg := NormalizePoolRouteConfig(PoolRouteConfig{Strategy: PoolStrategyAuto, SelectorLLMID: uuid.NewString(), SelectorTimeoutMs: 800})
	var gotSys, gotUser string
	ordered, tr := selectAutoCandidate(context.Background(), nil, db.GratiaLLM{ID: uuid.New(), Name: "pool-auto"}, cfg, cands, PoolRequestRequirements{
		SelectorQuery: "Write a recursive SQL CTE for monthly retention cohorts",
		SelectorCall: func(ctx context.Context, sysPrompt, usrPrompt string) (PoolSelectorCallResult, error) {
			gotSys = sysPrompt
			gotUser = usrPrompt
			return PoolSelectorCallResult{Content: `{"choice":2,"reason":"complex SQL query"}`, PromptTokens: 42, CompletionTokens: 12}, nil
		},
	})
	if tr == nil || tr.Fallback {
		t.Fatalf("expected valid selector decision without fallback, got %+v", tr)
	}
	if ordered[0].LLM.Name != "strong-pro" || ordered[1].LLM.Name != "fast-mini" || ordered[2].LLM.Name != "backup-std" {
		t.Fatalf("unexpected order: %s, %s, %s", ordered[0].LLM.Name, ordered[1].LLM.Name, ordered[2].LLM.Name)
	}
	if tr.ChosenModel != "strong-pro" || tr.Reason != "complex SQL query" {
		t.Fatalf("unexpected trace: %+v", tr)
	}
	if !strings.Contains(gotSys, "Complex SQL and code") || !strings.Contains(gotUser, "recursive SQL CTE") {
		t.Fatalf("prompt missing description or query: sys=%q user=%q", gotSys, gotUser)
	}
}

func TestSelectAutoCandidate_TimeoutFallsBackToPriority(t *testing.T) {
	cands := makeTestCandidates()
	cfg := NormalizePoolRouteConfig(PoolRouteConfig{Strategy: PoolStrategyAuto, SelectorLLMID: uuid.NewString(), SelectorTimeoutMs: 100})
	start := time.Now()
	ordered, tr := selectAutoCandidate(context.Background(), nil, db.GratiaLLM{ID: uuid.New(), Name: "pool-auto"}, cfg, cands, PoolRequestRequirements{
		SelectorQuery: "Hello world",
		SelectorCall: func(ctx context.Context, sysPrompt, usrPrompt string) (PoolSelectorCallResult, error) {
			select {
			case <-ctx.Done():
				return PoolSelectorCallResult{}, ctx.Err()
			case <-time.After(500 * time.Millisecond):
				return PoolSelectorCallResult{Content: `{"choice":2}`}, nil
			}
		},
	})
	if elapsed := time.Since(start); elapsed > 350*time.Millisecond {
		t.Fatalf("selector did not enforce strict timeout; elapsed=%v", elapsed)
	}
	if !tr.Fallback || tr.FallbackReason != "timeout" {
		t.Fatalf("expected timeout fallback, got %+v", tr)
	}
	if ordered[0].LLM.Name != "fast-mini" {
		t.Fatalf("expected priority fallback to fast-mini, got %s", ordered[0].LLM.Name)
	}
}

func TestSelectAutoCandidate_InvalidResponseAndErrorFallback(t *testing.T) {
	cands := makeTestCandidates()
	cfg := NormalizePoolRouteConfig(PoolRouteConfig{Strategy: PoolStrategyAuto, SelectorLLMID: uuid.NewString(), SelectorTimeoutMs: 800})

	for _, badOut := range []string{"not json", `{"choice":0}`, `{"choice":99}`, ""} {
		ordered, tr := selectAutoCandidate(context.Background(), nil, db.GratiaLLM{ID: uuid.New(), Name: "pool-auto"}, cfg, cands, PoolRequestRequirements{
			SelectorQuery: "test query",
			SelectorCall: func(ctx context.Context, _, _ string) (PoolSelectorCallResult, error) {
				return PoolSelectorCallResult{Content: badOut}, nil
			},
		})
		if !tr.Fallback || tr.FallbackReason != "invalid_response" {
			t.Fatalf("badOut=%q: expected invalid_response fallback, got %+v", badOut, tr)
		}
		if ordered[0].LLM.Name != "fast-mini" {
			t.Fatalf("badOut=%q: expected priority candidate, got %s", badOut, ordered[0].LLM.Name)
		}
	}

	ordered, tr := selectAutoCandidate(context.Background(), nil, db.GratiaLLM{ID: uuid.New(), Name: "pool-auto"}, cfg, cands, PoolRequestRequirements{
		SelectorQuery: "test query",
		SelectorCall: func(ctx context.Context, _, _ string) (PoolSelectorCallResult, error) {
			return PoolSelectorCallResult{}, errors.New("upstream 500")
		},
	})
	if !tr.Fallback || tr.FallbackReason != "error" || ordered[0].LLM.Name != "fast-mini" {
		t.Fatalf("expected error fallback to priority, got trace=%+v first=%s", tr, ordered[0].LLM.Name)
	}
}

func TestSelectAutoCandidate_SingleCandidateSkipsSelector(t *testing.T) {
	cands := makeTestCandidates()[:1]
	cfg := NormalizePoolRouteConfig(PoolRouteConfig{Strategy: PoolStrategyAuto, SelectorLLMID: uuid.NewString(), SelectorTimeoutMs: 800})
	called := false
	ordered, tr := selectAutoCandidate(context.Background(), nil, db.GratiaLLM{ID: uuid.New(), Name: "pool-auto"}, cfg, cands, PoolRequestRequirements{
		SelectorQuery: "Write SQL",
		SelectorCall: func(ctx context.Context, _, _ string) (PoolSelectorCallResult, error) {
			called = true
			return PoolSelectorCallResult{Content: `{"choice":1}`}, nil
		},
	})
	if called {
		t.Fatal("selector must NOT be called when only 1 eligible candidate remains")
	}
	if !tr.Skipped || tr.Reason != "single_candidate" || len(ordered) != 1 {
		t.Fatalf("unexpected trace/order: tr=%+v len=%d", tr, len(ordered))
	}
}

func TestExtractLastUserMessageAndTruncation(t *testing.T) {
	long := strings.Repeat("a", MaxSelectorQueryRunes+200)
	s := ExtractLastUserMessageFromSchema([]*schema.Message{
		{Role: schema.System, Content: "SECRET_API_KEY=sk-12345"},
		{Role: schema.User, Content: "old question"},
		{Role: schema.Assistant, Content: "old answer"},
		{Role: schema.User, Content: long},
	})
	if strings.Contains(s, "SECRET_API_KEY") || strings.Contains(s, "old question") {
		t.Fatalf("leaked system or earlier message: %q", s)
	}
	if len([]rune(s)) != MaxSelectorQueryRunes {
		t.Fatalf("expected truncated length %d, got %d", MaxSelectorQueryRunes, len([]rune(s)))
	}

	payload := map[string]any{
		"messages": []any{
			map[string]any{"role": "system", "content": "SECRET_SYSTEM"},
			map[string]any{"role": "user", "content": "final user question"},
		},
	}
	if got := ExtractLastUserMessageFromPayload(payload); got != "final user question" {
		t.Fatalf("expected final user question, got %q", got)
	}
}

func TestExecutePool_AutoIntegrationWithHardFilterAndFallback(t *testing.T) {
	ctx := context.Background()
	if err := db.Connect(); err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := db.Pool.Ping(ctx); err != nil {
		t.Skipf("postgres unavailable: %v", err)
	}
	if err := db.RunMigrations(ctx); err != nil {
		t.Fatalf("RunMigrations: %v", err)
	}
	q := db.New(db.Pool)

	suffix := uuid.NewString()[:8]
	fastExtra := []byte(`{"gm":{"type":"llm","region":"eu","capabilities":{"tools":true,"vision":false}}}`)
	proExtra := []byte(`{"gm":{"type":"llm","region":"eu","capabilities":{"tools":true,"vision":true}}}`)
	selExtra := []byte(`{"gm":{"type":"llm","region":"eu"}}`)

	fastLLM, err := q.CreateLLM(ctx, db.CreateLLMParams{Name: "auto-fast-" + suffix, Provider: "azure", ModelName: "gpt-5-mini", Enabled: true, Extra: fastExtra})
	if err != nil {
		t.Fatalf("create fast llm: %v", err)
	}
	proLLM, err := q.CreateLLM(ctx, db.CreateLLMParams{Name: "auto-pro-" + suffix, Provider: "azure", ModelName: "gpt-5", Enabled: true, Extra: proExtra})
	if err != nil {
		t.Fatalf("create pro llm: %v", err)
	}
	selLLM, err := q.CreateLLM(ctx, db.CreateLLMParams{Name: "auto-sel-" + suffix, Provider: "azure", ModelName: "gpt-5-nano", Enabled: true, Extra: selExtra})
	if err != nil {
		t.Fatalf("create sel llm: %v", err)
	}
	routeCfg := NormalizePoolRouteConfig(PoolRouteConfig{
		Strategy:          PoolStrategyAuto,
		SelectorLLMID:     selLLM.ID.String(),
		SelectorTimeoutMs: 500,
		AllowedRegions:    []string{"eu"},
		Members: []PoolMember{
			{LLMID: fastLLM.ID.String(), Enabled: true, Description: "Simple FAQ"},
			{LLMID: proLLM.ID.String(), Enabled: true, Description: "Complex SQL and vision"},
		},
	})
	poolExtra, _ := json.Marshal(map[string]any{"gm": map[string]any{"type": "llm", "route": routeCfg}})
	poolLLM, err := q.CreateLLM(ctx, db.CreateLLMParams{Name: "auto-pool-" + suffix, Provider: "gratia", ModelName: "auto-pool-" + suffix, Enabled: true, Extra: poolExtra})
	if err != nil {
		t.Fatalf("create pool llm: %v", err)
	}
	t.Cleanup(func() {
		_ = q.DeleteLLM(context.Background(), poolLLM.ID)
		_ = q.DeleteLLM(context.Background(), fastLLM.ID)
		_ = q.DeleteLLM(context.Background(), proLLM.ID)
		_ = q.DeleteLLM(context.Background(), selLLM.ID)
	})

	// 1. Hard filter (vision) leaves only proLLM -> selector must NOT be called.
	selCalled := false
	_, cand, trace, err := ExecutePool(ctx, q, poolLLM, PoolRequestRequirements{
		RequireCapabilities: []string{"vision"},
		SelectorQuery:       "Describe this chart",
		SelectorCall: func(ctx context.Context, _, _ string) (PoolSelectorCallResult, error) {
			selCalled = true
			return PoolSelectorCallResult{Content: `{"choice":1}`}, nil
		},
	}, func(attemptCtx context.Context, c PoolCandidate) (string, error) {
		return c.LLM.Name, nil
	})
	if err != nil || cand.LLM.ID != proLLM.ID || selCalled || trace.Selector == nil || !trace.Selector.Skipped {
		t.Fatalf("vision hard filter failed: err=%v cand=%s selCalled=%v trace=%+v", err, cand.LLM.Name, selCalled, trace.Selector)
	}

	// 2. Both eligible: selector picks proLLM (#2); proLLM fails 503 -> normal pool fallback to fastLLM (#1).
	var tried []string
	ctxAcc, _ := WithUsageAccumulator(ctx)
	res, cand, trace, err := ExecutePool(ctxAcc, q, poolLLM, PoolRequestRequirements{
		SelectorQuery: "Optimize this complex SQL query",
		SelectorCall: func(ctx context.Context, _, _ string) (PoolSelectorCallResult, error) {
			return PoolSelectorCallResult{Content: `{"choice":2,"reason":"complex SQL"}`, PromptTokens: 30, CompletionTokens: 10}, nil
		},
	}, func(attemptCtx context.Context, c PoolCandidate) (string, error) {
		tried = append(tried, c.LLM.Name)
		if c.LLM.ID == proLLM.ID {
			return "", &UpstreamHTTPError{StatusCode: http.StatusServiceUnavailable, Body: "overload"}
		}
		return "ok:" + c.LLM.Name, nil
	})
	if err != nil || res != "ok:"+fastLLM.Name || cand.LLM.ID != fastLLM.ID {
		t.Fatalf("expected fallback to fastLLM, got err=%v res=%q cand=%s", err, res, cand.LLM.Name)
	}
	if len(tried) != 2 || tried[0] != proLLM.Name || tried[1] != fastLLM.Name {
		t.Fatalf("expected order [pro, fast], got %v", tried)
	}
	if trace.Selector == nil || trace.Selector.ChosenModel != "gpt-5" || trace.Selector.Fallback {
		t.Fatalf("expected selector trace for chosen proLLM, got %+v", trace.Selector)
	}
	metaBytes := MergePoolTraceIntoMetadata(nil, LastPoolResolution(ctxAcc))
	if !strings.Contains(string(metaBytes), `"route_selector"`) || !strings.Contains(string(metaBytes), `"complex SQL"`) {
		t.Fatalf("expected route_selector in usage metadata, got %s", string(metaBytes))
	}

	// 3. SimulatePool with query runs selector and returns chosen order + selector trace.
	sim, err := SimulatePool(ctx, q, poolLLM, PoolRequestRequirements{
		SelectorQuery: "Optimize SQL",
		SelectorCall: func(ctx context.Context, _, _ string) (PoolSelectorCallResult, error) {
			return PoolSelectorCallResult{Content: `{"choice":2,"reason":"SQL task"}`}, nil
		},
	}, NewModelHealthRegistry(), time.Now())
	if err != nil || sim.Selector == nil || sim.Selector.Reason != "SQL task" || len(sim.SelectedOrder) < 1 || sim.SelectedOrder[0].LLMID != proLLM.ID.String() {
		t.Fatalf("unexpected simulation result: err=%v sim=%+v", err, sim)
	}
}
