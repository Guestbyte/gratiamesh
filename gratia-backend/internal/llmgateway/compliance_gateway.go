package llmgateway

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"strings"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// LLMComplianceMeta carries resolved provider/model compliance metadata for one call.
type LLMComplianceMeta struct {
	Queries      *db.Queries
	LLMID        uuid.UUID
	LLMName      string
	ProviderName string
	ProviderKind string
	ModelSent    string
	Region       string
	ZDR          bool
	NoTraining   bool
	MaskPII      bool
}

// CheckInstanceRegionAllowed enforces app_settings.allowed_llm_regions when configured.
// Empty allowed_llm_regions leaves routing behavior unchanged.
func CheckInstanceRegionAllowed(ctx context.Context, q *db.Queries, effectiveRegion, llmName string) error {
	if q == nil {
		return nil
	}
	allowed, err := q.GetAllowedLLMRegions(ctx)
	if err != nil || len(allowed) == 0 {
		return nil
	}
	norm := llmutil.NormalizeRegions(allowed)
	if len(norm) == 0 {
		return nil
	}
	eff := llmutil.NormalizeRegion(effectiveRegion)
	if eff == "" {
		return fmt.Errorf("llm %q: region is required by instance policy (allowed: %s)", llmName, strings.Join(norm, ", "))
	}
	for _, r := range norm {
		if r == eff {
			return nil
		}
	}
	return fmt.Errorf("llm %q: region %q is not allowed by instance policy (allowed: %s)", llmName, eff, strings.Join(norm, ", "))
}

// RecordLLMCallAudit inserts an admin-only audit_events row for an upstream LLM call.
// Prompt/response text is never stored, and outbound webhooks are skipped.
func RecordLLMCallAudit(ctx context.Context, meta LLMComplianceMeta, op, modelSent, modelResponse, status string, redactions int) {
	if meta.Queries == nil {
		return
	}
	if modelSent == "" {
		modelSent = meta.ModelSent
	}
	detail := map[string]interface{}{
		"provider":    meta.ProviderName,
		"model_sent":  modelSent,
		"operation":   op,
		"status":      status,
		"zdr":         meta.ZDR,
		"no_training": meta.NoTraining,
		"pii_masked":  meta.MaskPII,
	}
	if meta.ProviderKind != "" {
		detail["provider_kind"] = meta.ProviderKind
	}
	if modelResponse != "" {
		detail["model_response"] = modelResponse
	}
	if meta.Region != "" {
		detail["region"] = meta.Region
	}
	if redactions > 0 {
		detail["pii_redactions"] = redactions
	}
	detailBytes, _ := json.Marshal(detail)
	params := db.InsertAuditEventParams{
		Action:       "llm.call",
		ResourceType: "llm",
		Detail:       detailBytes,
	}
	if meta.LLMID != uuid.Nil {
		params.ResourceID = pgtype.Text{String: meta.LLMID.String(), Valid: true}
	}
	if meta.LLMName != "" {
		params.ResourceName = pgtype.Text{String: meta.LLMName, Valid: true}
	}
	if uid, err := auth.CurrentUserID(ctx); err == nil {
		if id, perr := uuid.Parse(uid); perr == nil {
			params.ActorUserID = uuid.NullUUID{UUID: id, Valid: true}
			if user, gerr := meta.Queries.GetUserByID(ctx, id); gerr == nil {
				params.ActorEmail = pgtype.Text{String: user.Email, Valid: true}
			}
		}
	}
	if _, err := meta.Queries.InsertAuditEvent(ctx, params); err != nil {
		log.Printf("audit: llm.call insert failed provider=%s model=%s: %v", meta.ProviderName, modelSent, err)
	}
}

type complianceGateway struct {
	inner Gateway
	meta  LLMComplianceMeta
}

func newComplianceGateway(inner Gateway, meta LLMComplianceMeta) Gateway {
	if inner == nil {
		return nil
	}
	return &complianceGateway{inner: inner, meta: meta}
}

func (g *complianceGateway) Unwrap() Gateway { return g.inner }

func unwrapBifrostClient(gw Gateway) (*BifrostClient, bool) {
	for gw != nil {
		if c, ok := gw.(*BifrostClient); ok {
			return c, true
		}
		if u, ok := gw.(interface{ Unwrap() Gateway }); ok {
			gw = u.Unwrap()
			continue
		}
		break
	}
	return nil, false
}

func (g *complianceGateway) ListModels(ctx context.Context) ([]Model, error) {
	return g.inner.ListModels(ctx)
}

func (g *complianceGateway) EnsureProvider(ctx context.Context, p ProviderSpec) error {
	return g.inner.EnsureProvider(ctx, p)
}

func (g *complianceGateway) DeleteProvider(ctx context.Context, name string) error {
	return g.inner.DeleteProvider(ctx, name)
}

func (g *complianceGateway) Usage(ctx context.Context, since time.Time) (UsageReport, error) {
	return g.inner.Usage(ctx, since)
}

func (g *complianceGateway) ChatCompletions(ctx context.Context, req ChatRequest) (io.ReadCloser, error) {
	op := "chat"
	if req.Stream {
		op = "chat_stream"
	}
	modelSent := req.Model
	if modelSent == "" {
		modelSent = g.meta.ModelSent
	}

	var scrubber *PIIScrubber
	if g.meta.MaskPII {
		scrubber = NewPIIScrubber()
		req = scrubber.MaskChatRequest(req)
	}

	rc, err := g.inner.ChatCompletions(ctx, req)
	if err != nil {
		RecordLLMCallAudit(ctx, g.meta, op, modelSent, "", "error", scrubber.Count())
		return nil, err
	}

	if req.Stream {
		return rewriteSSEStream(rc, scrubber, func(respModel string) {
			RecordUpstreamResolution(ctx, g.meta.ProviderName, modelSent, respModel)
			RecordLLMCallAudit(ctx, g.meta, op, modelSent, respModel, "ok", scrubber.Count())
		}), nil
	}

	raw, rerr := io.ReadAll(io.LimitReader(rc, maxChatCompletionBodyBytes+1))
	_ = rc.Close()
	if rerr != nil {
		RecordLLMCallAudit(ctx, g.meta, op, modelSent, "", "error", scrubber.Count())
		return nil, rerr
	}
	respModel := extractModelField(raw)
	if scrubber != nil && scrubber.Count() > 0 {
		raw = scrubber.UnmaskJSONPayload(raw)
	}
	RecordUpstreamResolution(ctx, g.meta.ProviderName, modelSent, respModel)
	RecordLLMCallAudit(ctx, g.meta, op, modelSent, respModel, "ok", scrubber.Count())
	return io.NopCloser(bytes.NewReader(raw)), nil
}
