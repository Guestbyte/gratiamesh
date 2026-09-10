package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/guardrails"

	"github.com/google/uuid"
)

func init() {
	register("quotas.status", actionTokenQuotaStatus)
	register("quotas.check", actionTokenQuotaCheck)
}

func actionTokenQuotaStatus(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	subjects, err := resolveQuotaSubjects(ctx, queries, args)
	if err != nil {
		return "", err
	}
	statuses, err := guardrails.StatusTokenQuotas(ctx, queries, subjects, time.Now().UTC())
	if err != nil {
		return "", fmt.Errorf("quota status: %w", err)
	}
	return encodeJSON(map[string]interface{}{
		"statuses": statuses,
		"subjects": subjectsView(subjects),
	})
}

func actionTokenQuotaCheck(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Reserved           int64  `json:"reserved"`
		EstimatedInputText string `json:"estimated_input_text"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)

	subjects, err := resolveQuotaSubjects(ctx, queries, args)
	if err != nil {
		return "", err
	}
	reserved := params.Reserved
	if reserved < 0 {
		reserved = 0
	}
	if text := strings.TrimSpace(params.EstimatedInputText); text != "" {
		est := guardrails.EstimateInputTokens(text)
		if est > reserved {
			reserved = est
		}
	}

	// Dry-run from StatusTokenQuotas + projected used+reserved (no IncBlock).
	statuses, err := guardrails.StatusTokenQuotas(ctx, queries, subjects, time.Now().UTC())
	if err != nil {
		return "", fmt.Errorf("quota check: %w", err)
	}
	allow := true
	var blocking map[string]interface{}
	projections := make([]map[string]interface{}, 0, len(statuses))
	for _, st := range statuses {
		projected := st.Used + reserved
		ok := projected < st.Limit
		item := map[string]interface{}{
			"subject":   st.Subject,
			"used":      st.Used,
			"reserved":  reserved,
			"projected": projected,
			"limit":     st.Limit,
			"period":    st.Period,
			"percent":   st.Percent,
			"allow":     ok,
			"exceeded":  !ok,
		}
		if st.ResetsAt != nil {
			item["resets_at"] = st.ResetsAt.UTC().Format(time.RFC3339)
		}
		projections = append(projections, item)
		if !ok && allow {
			allow = false
			msg := fmt.Sprintf(
				"Token quota would be exceeded for %s (%d used + %d reserved / %d, period=%s).",
				st.Subject, st.Used, reserved, st.Limit, st.Period,
			)
			if reserved == 0 {
				msg = fmt.Sprintf("Token quota exceeded for %s (%d / %d, period=%s).", st.Subject, st.Used, st.Limit, st.Period)
			}
			if st.ResetsAt != nil {
				msg = fmt.Sprintf("%s Resets at %s.", msg, st.ResetsAt.UTC().Format(time.RFC3339))
			}
			blocking = map[string]interface{}{
				"subject":   st.Subject,
				"message":   msg,
				"used":      st.Used,
				"reserved":  reserved,
				"projected": projected,
				"limit":     st.Limit,
				"period":    st.Period,
			}
			if st.ResetsAt != nil {
				blocking["resets_at"] = st.ResetsAt.UTC().Format(time.RFC3339)
			}
		}
	}

	out := map[string]interface{}{
		"allow":       allow,
		"reserved":    reserved,
		"subjects":    subjectsView(subjects),
		"projections": projections,
	}
	if blocking != nil {
		out["blocking"] = blocking
	}
	return encodeJSON(out)
}

func resolveQuotaSubjects(ctx context.Context, queries *db.Queries, args json.RawMessage) (guardrails.Subjects, error) {
	var params struct {
		UserID    string `json:"user_id"`
		Email     string `json:"email"`
		AgentID   string `json:"agent_id"`
		Indicator string `json:"indicator"`
		LLMID     string `json:"llm_id"`
		LLMName   string `json:"llm_name"`
		Only      string `json:"only"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return guardrails.Subjects{}, err
	}

	subjects := guardrails.Subjects{}
	has := false

	if strings.TrimSpace(params.UserID) != "" || strings.TrimSpace(params.Email) != "" {
		user, err := resolveUser(ctx, queries, params.UserID, params.Email)
		if err != nil {
			return guardrails.Subjects{}, err
		}
		subjects.UserID = user.ID
		has = true
	}
	if strings.TrimSpace(params.AgentID) != "" || strings.TrimSpace(params.Indicator) != "" {
		agent, err := resolveAgent(ctx, queries, params.AgentID, params.Indicator)
		if err != nil {
			return guardrails.Subjects{}, err
		}
		subjects.AgentID = uuid.NullUUID{UUID: agent.ID, Valid: true}
		has = true
	}
	if strings.TrimSpace(params.LLMID) != "" || strings.TrimSpace(params.LLMName) != "" {
		llm, err := resolveLLM(ctx, queries, params.LLMID, params.LLMName)
		if err != nil {
			return guardrails.Subjects{}, err
		}
		subjects.LLMID = uuid.NullUUID{UUID: llm.ID, Valid: true}
		has = true
	}
	if !has {
		return guardrails.Subjects{}, fmt.Errorf("provide at least one subject: user_id/email, agent_id/indicator, or llm_id/llm_name")
	}

	switch strings.TrimSpace(strings.ToLower(params.Only)) {
	case "user":
		subjects.AgentID = uuid.NullUUID{}
		subjects.LLMID = uuid.NullUUID{}
		if subjects.UserID == uuid.Nil {
			return guardrails.Subjects{}, fmt.Errorf("only=user requires user_id or email")
		}
	case "agent":
		subjects.UserID = uuid.Nil
		subjects.LLMID = uuid.NullUUID{}
		if !subjects.AgentID.Valid {
			return guardrails.Subjects{}, fmt.Errorf("only=agent requires agent_id or indicator")
		}
	case "llm":
		subjects.UserID = uuid.Nil
		subjects.AgentID = uuid.NullUUID{}
		if !subjects.LLMID.Valid {
			return guardrails.Subjects{}, fmt.Errorf("only=llm requires llm_id or llm_name")
		}
	case "", "all":
		// keep all resolved subjects
	default:
		return guardrails.Subjects{}, fmt.Errorf("only must be user, agent, llm, or omitted")
	}
	return subjects, nil
}

func subjectsView(s guardrails.Subjects) map[string]interface{} {
	out := map[string]interface{}{}
	if s.UserID != uuid.Nil {
		out["userId"] = s.UserID.String()
	}
	if s.AgentID.Valid {
		out["agentId"] = s.AgentID.UUID.String()
	}
	if s.LLMID.Valid {
		out["llmId"] = s.LLMID.UUID.String()
	}
	return out
}

// encodeTokenQuotaForStore validates UI/API quota JSON. nil/null → SQL NULL (inherit).
func encodeTokenQuotaForStore(raw json.RawMessage, defaultTZ string) ([]byte, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	spec, err := guardrails.ParseSpec(raw)
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return nil, nil
	}
	norm, err := guardrails.NormalizeSpec(spec, defaultTZ)
	if err != nil {
		return nil, err
	}
	return guardrails.SpecToJSON(norm)
}

func encodeRunBudgetForStore(raw json.RawMessage) ([]byte, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	b, err := guardrails.ParseRunBudget(raw)
	if err != nil {
		return nil, err
	}
	return guardrails.RunBudgetToJSON(b)
}

func tokenQuotaFallbackTZ(ctx context.Context, queries *db.Queries) string {
	settings, err := queries.GetAppSettings(ctx)
	if err != nil || strings.TrimSpace(settings.TokenQuotaTimezone) == "" {
		return "UTC"
	}
	return settings.TokenQuotaTimezone
}

func jsonBlobAPI(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func applyOptionalTokenQuota(existing []byte, opt optionalJSON, defaultTZ string) ([]byte, error) {
	if !opt.Set {
		return existing, nil
	}
	return encodeTokenQuotaForStore(opt.Raw, defaultTZ)
}

func applyOptionalRunBudget(existing []byte, opt optionalJSON) ([]byte, error) {
	if !opt.Set {
		return existing, nil
	}
	return encodeRunBudgetForStore(opt.Raw)
}
