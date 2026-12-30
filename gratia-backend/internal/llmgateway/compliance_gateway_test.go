package llmgateway

import (
	"context"
	"io"
	"strings"
	"testing"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

type stubGateway struct {
	lastReq ChatRequest
	resp    string
}

func (s *stubGateway) ListModels(context.Context) ([]Model, error)           { return nil, nil }
func (s *stubGateway) EnsureProvider(context.Context, ProviderSpec) error    { return nil }
func (s *stubGateway) DeleteProvider(context.Context, string) error          { return nil }
func (s *stubGateway) Usage(context.Context, time.Time) (UsageReport, error) { return UsageReport{}, nil }
func (s *stubGateway) ChatCompletions(_ context.Context, req ChatRequest) (io.ReadCloser, error) {
	s.lastReq = req
	return io.NopCloser(strings.NewReader(s.resp)), nil
}

func TestComplianceGateway_MasksAndRehydratesNonStreaming(t *testing.T) {
	stub := &stubGateway{
		resp: "{\"model\":\"gpt-4o-2024-11-20\",\"choices\":[{\"message\":{\"role\":\"assistant\",\"content\":\"Sent to <<PII_EMAIL_1>>\"}}]}",
	}
	gw := newComplianceGateway(stub, LLMComplianceMeta{
		ProviderName: "openai",
		ModelSent:    "openai/gpt-4o",
		MaskPII:      true,
	})
	ctx, acc := WithUsageAccumulator(context.Background())
	rc, err := gw.ChatCompletions(ctx, ChatRequest{
		Model:    "openai/gpt-4o",
		Messages: []ChatMessage{{Role: "user", Content: "Mail bob@example.com"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(rc)
	_ = rc.Close()

	sentContent, _ := stub.lastReq.Messages[0].Content.(string)
	if strings.Contains(sentContent, "bob@example.com") {
		t.Fatalf("expected email masked before upstream, got %q", sentContent)
	}
	if !strings.Contains(string(raw), "Sent to bob@example.com") {
		t.Fatalf("expected email rehydrated in response, got %s", string(raw))
	}
	prov, sent, resp := acc.LastUpstream()
	if prov != "openai" || sent != "openai/gpt-4o" || resp != "gpt-4o-2024-11-20" {
		t.Fatalf("unexpected upstream resolution: prov=%q sent=%q resp=%q", prov, sent, resp)
	}
}

func TestRegionInheritanceAndInstancePolicy(t *testing.T) {
	q, ctx := setupTestDB(t)

	prevRegions, _ := q.GetAllowedLLMRegions(ctx)
	t.Cleanup(func() { _, _ = q.UpdateAllowedLLMRegions(context.Background(), prevRegions) })
	_, _ = q.UpdateAllowedLLMRegions(ctx, []string{})

	provName := "euprov-" + uuid.New().String()[:6]
	prov, err := q.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
		Name:       provName,
		Kind:       "openai",
		Config:     []byte("{}"),
		Enabled:    true,
		Upstream:   UpstreamBifrost,
		Region:     pgtype.Text{String: "eu-west", Valid: true},
		Zdr:        true,
		NoTraining: true,
		MaskPii:    false,
	})
	if err != nil {
		t.Fatal(err)
	}
	cleanupProvider(t, q, prov.ID)

	inheritedLLM, err := q.CreateLLM(ctx, db.CreateLLMParams{
		Name:      provName + "-inherited",
		Provider:  provName,
		ModelName: "gpt-4o-mini",
		Enabled:   true,
		Extra:     []byte("{}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteLLM(context.Background(), inheritedLLM.ID) })

	overrideLLM, err := q.CreateLLM(ctx, db.CreateLLMParams{
		Name:      provName + "-us-override",
		Provider:  provName,
		ModelName: "gpt-4o",
		Enabled:   true,
		Extra:     []byte("{\"gm\":{\"type\":\"llm\",\"region\":\"us-east\",\"mask_pii\":true}}"),
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = q.DeleteLLM(context.Background(), overrideLLM.ID) })

	// 1. With no instance region constraint, both resolve cleanly.
	r1, err := ResolveLLMUpstreamRoute(ctx, q, inheritedLLM)
	if err != nil {
		t.Fatalf("expected inheritedLLM allowed with no policy, got: %v", err)
	}
	if r1.Compliance.Region != "eu-west" || !r1.Compliance.ZDR || !r1.Compliance.NoTraining || r1.Compliance.MaskPII {
		t.Fatalf("unexpected inherited compliance: %+v", r1.Compliance)
	}
	r2, err := ResolveLLMUpstreamRoute(ctx, q, overrideLLM)
	if err != nil {
		t.Fatalf("expected overrideLLM allowed with no policy, got: %v", err)
	}
	if r2.Compliance.Region != "us-east" || !r2.Compliance.MaskPII {
		t.Fatalf("unexpected override compliance: %+v", r2.Compliance)
	}

	// 2. Configure instance allowed_llm_regions = ["eu-west"] -> inheritedLLM passes, overrideLLM blocked.
	if _, err := q.UpdateAllowedLLMRegions(ctx, []string{"eu-west"}); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveLLMUpstreamRoute(ctx, q, inheritedLLM); err != nil {
		t.Fatalf("expected eu-west inheritedLLM allowed, got: %v", err)
	}
	if _, err := ResolveLLMUpstreamRoute(ctx, q, overrideLLM); err == nil {
		t.Fatal("expected us-east overrideLLM to be rejected by instance policy")
	}

	// 3. Pool evaluation inherits provider region and enforces instance policy.
	poolLLM := db.GratiaLLM{ID: uuid.New(), Name: "region-pool", Provider: "gratia", Enabled: true}
	cfg := PoolRouteConfig{
		Strategy: PoolStrategyPriority,
		Members: []PoolMember{
			{LLMID: overrideLLM.ID.String(), Enabled: true},
			{LLMID: inheritedLLM.ID.String(), Enabled: true},
		},
	}
	cands, evals, _, err := EvaluatePoolMembers(ctx, q, poolLLM, cfg, PoolRequestRequirements{}, DefaultModelHealth, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(cands) != 1 || cands[0].LLM.ID != inheritedLLM.ID {
		t.Fatalf("expected only eu-west inheritedLLM eligible, got cands=%d evals=%+v", len(cands), evals)
	}

	// 4. Compliance gateway writes admin llm.call audit event with exact provider & model.
	stub := &stubGateway{
		resp: "{\"model\":\"gpt-4o-mini-2025-01\",\"choices\":[{\"message\":{\"role\":\"assistant\",\"content\":\"ok\"}}]}",
	}
	gw := newComplianceGateway(stub, r1.Compliance)
	rc, err := gw.ChatCompletions(ctx, ChatRequest{
		Model:    r1.ModelID,
		Messages: []ChatMessage{{Role: "user", Content: "secret prompt text"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(rc)
	_ = rc.Close()

	rows, err := q.ListAuditEvents(ctx, db.ListAuditEventsParams{
		Action:     pgtype.Text{String: "llm.call", Valid: true},
		ResourceID: pgtype.Text{String: inheritedLLM.ID.String(), Valid: true},
		RowLimit:   5,
	})
	if err != nil || len(rows) == 0 {
		t.Fatalf("expected llm.call audit event: err=%v len=%d", err, len(rows))
	}
	detail := string(rows[0].Detail)
	if !strings.Contains(detail, provName) || !strings.Contains(detail, "gpt-4o-mini-2025-01") || !strings.Contains(detail, "eu-west") {
		t.Fatalf("unexpected llm.call audit detail: %s", detail)
	}
	if strings.Contains(detail, "secret prompt text") {
		t.Fatalf("audit detail must never store prompt text: %s", detail)
	}
}
