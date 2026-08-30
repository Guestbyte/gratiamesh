package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"gratia/internal/agents"
	"gratia/internal/agents/contextpolicy"
	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/platformassist"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("agents.create", actionCreateAgent)
	register("agents.update", actionUpdateAgent)
	register("agents.delete", actionDeleteAgent)
}

func actionCreateAgent(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Indicator       string          `json:"indicator"`
		Name            string          `json:"name"`
		AgentType       string          `json:"agent_type"`
		LLMID           string          `json:"llm_id"`
		LLMName         string          `json:"llm_name"`
		Description     string          `json:"description"`
		SystemPrompt    string          `json:"system_prompt"`
		Temperature     *float64        `json:"temperature"`
		Enabled         *bool           `json:"enabled"`
		KnowledgeIDs    []string        `json:"knowledge_ids"`
		ChatMemoryLimit *int            `json:"chat_memory_limit"`
		ContextPolicy   json.RawMessage `json:"context_policy"`
		Confirm         bool            `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	if name == "" {
		return "", fmt.Errorf("name is required")
	}
	agentType, err := agents.ValidateAgentType(params.AgentType)
	if err != nil {
		return "", err
	}
	indicator, err := uniqueAgentIndicator(ctx, queries, name, params.Indicator)
	if err != nil {
		return "", err
	}
	llmID, err := resolveOptionalLLM(ctx, queries, params.LLMID, params.LLMName)
	if err != nil {
		return "", err
	}
	knowledgeIDs, err := parseUUIDList(params.KnowledgeIDs, "knowledge_ids")
	if err != nil {
		return "", err
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	limit := int32(20)
	if params.ChatMemoryLimit != nil && *params.ChatMemoryLimit > 0 {
		limit = int32(*params.ChatMemoryLimit)
	}
	cp, err := encodeContextPolicyRaw(params.ContextPolicy)
	if err != nil {
		return "", err
	}
	created, err := queries.CreateAgent(ctx, db.CreateAgentParams{
		Indicator:           indicator,
		Name:                name,
		AgentType:           agentType,
		LLMID:               llmID,
		Description:         pgText(params.Description),
		SystemPrompt:        pgText(params.SystemPrompt),
		Temperature:         pgFloat(params.Temperature),
		Enabled:             enabled,
		KnowledgeIds:        knowledgeIDs,
		ChatMemoryLimit:     limit,
		OrchestrationConfig: []byte("{}"),
		RequireRagCitation:  false,
		ContextPolicy:       cp,
	})
	if err != nil {
		return "", fmt.Errorf("create agent: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "agent",
		ResourceID: created.ID.String(), ResourceName: created.Indicator,
		Summary: "created agent via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"created": true, "agent": agentSummary(created)})
}

func actionUpdateAgent(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID              string           `json:"id"`
		Indicator       string           `json:"indicator"`
		Name            *string          `json:"name"`
		AgentType       *string          `json:"agent_type"`
		LLMID           *string          `json:"llm_id"`
		LLMName         *string          `json:"llm_name"`
		ClearLLM        bool             `json:"clear_llm"`
		Description     *string          `json:"description"`
		SystemPrompt    *string          `json:"system_prompt"`
		Temperature     *float64         `json:"temperature"`
		Enabled         *bool            `json:"enabled"`
		KnowledgeIDs    *[]string        `json:"knowledge_ids"`
		ChatMemoryLimit *int             `json:"chat_memory_limit"`
		ContextPolicy   *json.RawMessage `json:"context_policy"`
		TokenQuota      optionalJSON     `json:"token_quota"`
		RunBudget       optionalJSON     `json:"run_budget"`
		Confirm         bool             `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.update"); err != nil {
		return "", err
	}
	lookup := params.Indicator
	if lookup == "" && params.Name != nil {
		lookup = *params.Name
	}
	existing, err := resolveAgent(ctx, queries, params.ID, lookup)
	if err != nil {
		return "", err
	}

	name := existing.Name
	if params.Name != nil {
		n := strings.TrimSpace(*params.Name)
		if n == "" {
			return "", fmt.Errorf("name cannot be empty")
		}
		// Only rename when name was not the sole lookup key matching this agent.
		if params.ID != "" || params.Indicator != "" || !strings.EqualFold(n, existing.Name) {
			name = n
		}
	}
	agentType := existing.AgentType
	if params.AgentType != nil {
		agentType, err = agents.ValidateAgentType(*params.AgentType)
		if err != nil {
			return "", err
		}
	}
	llmID := existing.LLMID
	if params.ClearLLM {
		llmID = uuid.NullUUID{}
	} else if params.LLMID != nil || params.LLMName != nil {
		idStr, nameStr := "", ""
		if params.LLMID != nil {
			idStr = *params.LLMID
		}
		if params.LLMName != nil {
			nameStr = *params.LLMName
		}
		llmID, err = resolveOptionalLLM(ctx, queries, idStr, nameStr)
		if err != nil {
			return "", err
		}
	}
	desc := existing.Description
	if params.Description != nil {
		desc = pgText(*params.Description)
	}
	prompt := existing.SystemPrompt
	if params.SystemPrompt != nil {
		prompt = pgText(*params.SystemPrompt)
	}
	temp := existing.Temperature
	if params.Temperature != nil {
		temp = pgFloat(params.Temperature)
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	knowledgeIDs := existing.KnowledgeIds
	if params.KnowledgeIDs != nil {
		knowledgeIDs, err = parseUUIDList(*params.KnowledgeIDs, "knowledge_ids")
		if err != nil {
			return "", err
		}
	}
	limit := existing.ChatMemoryLimit
	if params.ChatMemoryLimit != nil && *params.ChatMemoryLimit > 0 {
		limit = int32(*params.ChatMemoryLimit)
	}
	cp := existing.ContextPolicy
	if params.ContextPolicy != nil {
		cp, err = encodeContextPolicyRaw(*params.ContextPolicy)
		if err != nil {
			return "", err
		}
	}
	tokenQuota, err := applyOptionalTokenQuota(existing.TokenQuota, params.TokenQuota, tokenQuotaFallbackTZ(ctx, queries))
	if err != nil {
		return "", fmt.Errorf("token_quota: %w", err)
	}
	runBudget, err := applyOptionalRunBudget(existing.RunBudget, params.RunBudget)
	if err != nil {
		return "", fmt.Errorf("run_budget: %w", err)
	}

	updated, err := queries.UpdateAgent(ctx, db.UpdateAgentParams{
		ID:                  existing.ID,
		Name:                name,
		AgentType:           agentType,
		LLMID:               llmID,
		Description:         desc,
		SystemPrompt:        prompt,
		Temperature:         temp,
		Enabled:             enabled,
		AvatarURL:           existing.AvatarURL,
		KnowledgeIds:        knowledgeIDs,
		ChatMemoryLimit:     limit,
		OrchestrationConfig: existing.OrchestrationConfig,
		TokenQuota:          tokenQuota,
		RunBudget:           runBudget,
		RequireRagCitation:  pgtype.Bool{Bool: existing.RequireRagCitation, Valid: true},
		ReasoningEffort:     existing.ReasoningEffort,
		ContextPolicy:       cp,
	})
	if err != nil {
		return "", fmt.Errorf("update agent: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "agent",
		ResourceID: updated.ID.String(), ResourceName: updated.Indicator,
		Summary: "updated agent via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "agent": agentSummary(updated)})
}

func actionDeleteAgent(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID        string `json:"id"`
		Indicator string `json:"indicator"`
		Name      string `json:"name"`
		Force     bool   `json:"force"`
		Confirm   bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "agents.delete"); err != nil {
		return "", err
	}
	key := params.Indicator
	if key == "" {
		key = params.Name
	}
	existing, err := resolveAgent(ctx, queries, params.ID, key)
	if err != nil {
		return "", err
	}
	if existing.Indicator == platformassist.Indicator && !params.Force {
		return "", fmt.Errorf("refusing to delete system agent %q without force=true", platformassist.Indicator)
	}
	if err := queries.DeleteAgent(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete agent: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "agent",
		ResourceID: existing.ID.String(), ResourceName: existing.Indicator,
		Summary: "deleted agent via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"deleted":   true,
		"id":        existing.ID.String(),
		"indicator": existing.Indicator,
		"name":      existing.Name,
	})
}

func agentSummary(a db.GratiaAgent) map[string]interface{} {
	out := map[string]interface{}{
		"id":              a.ID.String(),
		"indicator":       a.Indicator,
		"name":            a.Name,
		"agentType":       a.AgentType,
		"enabled":         a.Enabled,
		"chatMemoryLimit": a.ChatMemoryLimit,
		"knowledgeIds":    uuidStrings(a.KnowledgeIds),
	}
	if a.LLMID.Valid {
		out["llmId"] = a.LLMID.UUID.String()
	}
	if a.Description.Valid && a.Description.String != "" {
		out["description"] = a.Description.String
	}
	if a.SystemPrompt.Valid && a.SystemPrompt.String != "" {
		out["systemPrompt"] = truncate(a.SystemPrompt.String, 500)
	}
	if a.Temperature.Valid {
		out["temperature"] = a.Temperature.Float64
	}
	if len(a.ContextPolicy) > 0 && string(a.ContextPolicy) != "null" {
		var v any
		if err := json.Unmarshal(a.ContextPolicy, &v); err == nil {
			out["contextPolicy"] = v
		}
	}
	if q := jsonBlobAPI(a.TokenQuota); q != nil {
		out["tokenQuota"] = q
	}
	if b := jsonBlobAPI(a.RunBudget); b != nil {
		out["runBudget"] = b
	}
	if a.UpdatedAt.Valid {
		out["updatedAt"] = a.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}

func resolveOptionalLLM(ctx context.Context, queries *db.Queries, idStr, name string) (uuid.NullUUID, error) {
	idStr = strings.TrimSpace(idStr)
	name = strings.TrimSpace(name)
	if idStr == "" && name == "" {
		return uuid.NullUUID{}, nil
	}
	if idStr != "" {
		id, err := uuid.Parse(idStr)
		if err != nil {
			return uuid.NullUUID{}, fmt.Errorf("invalid llm_id")
		}
		if _, err := queries.GetLLMByID(ctx, id); err != nil {
			return uuid.NullUUID{}, fmt.Errorf("llm not found")
		}
		return uuid.NullUUID{UUID: id, Valid: true}, nil
	}
	llm, err := queries.GetLLMByName(ctx, name)
	if err != nil {
		return uuid.NullUUID{}, fmt.Errorf("llm not found: %s", name)
	}
	return uuid.NullUUID{UUID: llm.ID, Valid: true}, nil
}

func parseUUIDList(raw []string, field string) ([]uuid.UUID, error) {
	out := make([]uuid.UUID, 0, len(raw))
	for _, s := range raw {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		id, err := uuid.Parse(s)
		if err != nil {
			return nil, fmt.Errorf("invalid %s entry %q", field, s)
		}
		out = append(out, id)
	}
	return out, nil
}

func uniqueAgentIndicator(ctx context.Context, queries *db.Queries, name, requested string) (string, error) {
	base := strings.TrimSpace(requested)
	if base == "" {
		base = slugifyIndicator(name)
	}
	if base == "" {
		return "", fmt.Errorf("indicator could not be derived from name")
	}
	candidate := base
	for n := 2; ; n++ {
		_, err := queries.GetAgentByIndicator(ctx, candidate)
		if err != nil {
			return candidate, nil
		}
		candidate = fmt.Sprintf("%s-%d", base, n)
		if n > 1000 {
			return "", fmt.Errorf("could not allocate unique indicator")
		}
	}
}

var nonIndicator = regexp.MustCompile(`[^a-z0-9]+`)

func slugifyIndicator(name string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(strings.TrimSpace(name)) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) || r == '-' || r == '_' {
			b.WriteRune(r)
		} else if unicode.IsSpace(r) {
			b.WriteByte('-')
		}
	}
	s := nonIndicator.ReplaceAllString(b.String(), "-")
	s = strings.Trim(s, "-")
	if len(s) > 64 {
		s = s[:64]
		s = strings.Trim(s, "-")
	}
	return s
}

func pgText(s string) pgtype.Text {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}

func pgFloat(p *float64) pgtype.Float8 {
	if p == nil {
		return pgtype.Float8{}
	}
	v := *p
	if v < 0 {
		v = 0
	}
	if v > 2 {
		v = 2
	}
	return pgtype.Float8{Float64: v, Valid: true}
}

func encodeContextPolicyRaw(raw json.RawMessage) ([]byte, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	p, err := contextpolicy.Parse(raw)
	if err != nil {
		return nil, err
	}
	return json.Marshal(p)
}
