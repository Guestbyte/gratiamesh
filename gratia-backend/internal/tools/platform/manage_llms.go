package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"strings"

	"gratia/internal/audit"
	"gratia/internal/db"
	"gratia/internal/llmgateway"
	"gratia/internal/llmutil"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("llms.create", actionCreateLLM)
	register("llms.update", actionUpdateLLM)
	register("llms.delete", actionDeleteLLM)
}

func actionCreateLLM(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Name            string                 `json:"name"`
		Provider        string                 `json:"provider"`
		ModelName       string                 `json:"model_name"`
		Type            string                 `json:"type"`
		BaseURL         string                 `json:"base_url"`
		Enabled         *bool                  `json:"enabled"`
		MaxInputTokens  int32                  `json:"max_input_tokens"`
		MaxOutputTokens int32                  `json:"max_output_tokens"`
		Temperature     *float64               `json:"temperature"`
		Extra           map[string]interface{} `json:"extra"`
		Confirm         bool                   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "llms.create"); err != nil {
		return "", err
	}
	name := strings.TrimSpace(params.Name)
	provider := strings.TrimSpace(params.Provider)
	model := strings.TrimSpace(params.ModelName)
	if name == "" || provider == "" || model == "" {
		return "", fmt.Errorf("name, provider and model_name are required")
	}
	provider = llmgateway.BifrostProviderName(provider)
	if !llmutil.IsPoolProvider(provider) {
		// Key lives on the provider credential; model creation requires it.
		if _, err := llmgateway.ResolveLLMAPIKey(ctx, queries, db.GratiaLLM{Name: name, Provider: provider}); err != nil {
			return "", fmt.Errorf("provider %q has no active shared credential; create it first (llm providers create)", provider)
		}
	}
	enabled := true
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	extraJSON, err := buildPlatformLLMExtra(params.Type, params.Extra, nil)
	if err != nil {
		return "", err
	}
	created, err := queries.CreateLLM(ctx, db.CreateLLMParams{
		Name:            name,
		Provider:        provider,
		ModelName:       model,
		BaseURL:         pgText(params.BaseURL),
		Enabled:         enabled,
		MaxInputTokens:  pgInt4(params.MaxInputTokens),
		MaxOutputTokens: pgInt4(params.MaxOutputTokens),
		Temperature:     pgFloat(params.Temperature),
		Extra:           extraJSON,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			return "", fmt.Errorf("an LLM named %q already exists", name)
		}
		return "", fmt.Errorf("create llm: %w", err)
	}
	if err := llmgateway.NewLLMSyncer().AfterCreate(ctx, queries, created); err != nil {
		_ = llmgateway.NewLLMSyncer().AfterDelete(ctx, created)
		_ = queries.DeleteLLM(ctx, created.ID)
		log.Printf("[platform/llms] bifrost sync failed: %v", err)
		return "", fmt.Errorf("bifrost sync failed: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "create", ResourceType: "llm",
		ResourceID: created.ID.String(), ResourceName: created.Name,
		Summary: "created LLM via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"created": true, "llm": llmSummary(created)})
}

func actionUpdateLLM(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID              string                 `json:"id"`
		Name            string                 `json:"name"`
		NewName         *string                `json:"new_name"`
		Provider        *string                `json:"provider"`
		ModelName       *string                `json:"model_name"`
		Type            *string                `json:"type"`
		BaseURL         *string                `json:"base_url"`
		Enabled         *bool                  `json:"enabled"`
		MaxInputTokens  *int32                 `json:"max_input_tokens"`
		MaxOutputTokens *int32                 `json:"max_output_tokens"`
		Temperature     *float64               `json:"temperature"`
		Extra           map[string]interface{} `json:"extra"`
		TokenQuota      optionalJSON           `json:"token_quota"`
		Confirm         bool                   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "llms.update"); err != nil {
		return "", err
	}
	existing, err := resolveLLM(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	name := existing.Name
	if params.NewName != nil {
		n := strings.TrimSpace(*params.NewName)
		if n == "" {
			return "", fmt.Errorf("new_name cannot be empty")
		}
		name = n
	}
	provider := existing.Provider
	if params.Provider != nil && strings.TrimSpace(*params.Provider) != "" {
		provider = llmgateway.BifrostProviderName(strings.TrimSpace(*params.Provider))
	}
	model := existing.ModelName
	if params.ModelName != nil && strings.TrimSpace(*params.ModelName) != "" {
		model = strings.TrimSpace(*params.ModelName)
	}
	baseURL := existing.BaseURL
	if params.BaseURL != nil {
		baseURL = pgText(*params.BaseURL)
	}
	enabled := existing.Enabled
	if params.Enabled != nil {
		enabled = *params.Enabled
	}
	maxIn := existing.MaxInputTokens
	if params.MaxInputTokens != nil {
		maxIn = pgInt4(*params.MaxInputTokens)
	}
	maxOut := existing.MaxOutputTokens
	if params.MaxOutputTokens != nil {
		maxOut = pgInt4(*params.MaxOutputTokens)
	}
	temp := existing.Temperature
	if params.Temperature != nil {
		temp = pgFloat(params.Temperature)
	}
	typ := ""
	if params.Type != nil {
		typ = *params.Type
	}
	extraJSON, err := buildPlatformLLMExtra(typ, params.Extra, existing.Extra)
	if err != nil {
		return "", err
	}
	tokenQuota, err := applyOptionalTokenQuota(existing.TokenQuota, params.TokenQuota, tokenQuotaFallbackTZ(ctx, queries))
	if err != nil {
		return "", fmt.Errorf("token_quota: %w", err)
	}
	updated, err := queries.UpdateLLM(ctx, db.UpdateLLMParams{
		ID:              existing.ID,
		Name:            name,
		Provider:        provider,
		ModelName:       model,
		BaseURL:         baseURL,
		Enabled:         enabled,
		MaxInputTokens:  maxIn,
		MaxOutputTokens: maxOut,
		Temperature:     temp,
		Extra:           extraJSON,
		TokenQuota:      tokenQuota,
	})
	if err != nil {
		if db.IsUniqueViolation(err) {
			return "", fmt.Errorf("an LLM named %q already exists", name)
		}
		return "", fmt.Errorf("update llm: %w", err)
	}
	if err := llmgateway.NewLLMSyncer().AfterUpdate(ctx, queries, updated, existing.Provider); err != nil {
		log.Printf("[platform/llms] bifrost sync failed: %v", err)
		return "", fmt.Errorf("bifrost sync failed: %w", err)
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "update", ResourceType: "llm",
		ResourceID: updated.ID.String(), ResourceName: updated.Name,
		Summary: "updated LLM via platform assistant",
	})
	return encodeJSON(map[string]interface{}{"updated": true, "llm": llmSummary(updated)})
}

func actionDeleteLLM(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Force   bool   `json:"force"`
		Confirm bool   `json:"confirm"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "llms.delete"); err != nil {
		return "", err
	}
	existing, err := resolveLLM(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	llmRef := uuid.NullUUID{UUID: existing.ID, Valid: true}
	agentCount, err := queries.CountAgentsUsingLLM(ctx, llmRef)
	if err != nil {
		return "", err
	}
	knowledgeCount, err := queries.CountKnowledgeUsingLLM(ctx, llmRef)
	if err != nil {
		return "", err
	}
	if allLLMs, lerr := queries.ListLLMs(ctx); lerr == nil {
		for _, row := range allLLMs {
			if !llmgateway.IsPoolLLM(row) || row.ID == existing.ID {
				continue
			}
			for _, ref := range llmgateway.PoolMemberLLMRefs(row.Extra) {
				if ref == existing.ID {
					return "", fmt.Errorf("cannot delete LLM %q: referenced by model pool %q", existing.Name, row.Name)
				}
			}
		}
	}
	if (agentCount > 0 || knowledgeCount > 0) && !params.Force {
		return "", fmt.Errorf("llm %q is used by %d agent(s) and %d knowledge collection(s); pass force=true to delete anyway",
			existing.Name, agentCount, knowledgeCount)
	}
	if err := queries.DeleteLLM(ctx, existing.ID); err != nil {
		return "", fmt.Errorf("delete llm: %w", err)
	}
	_ = llmgateway.NewLLMSyncer().AfterDelete(ctx, existing)
	audit.Record(ctx, queries, audit.Event{
		Action: "delete", ResourceType: "llm",
		ResourceID: existing.ID.String(), ResourceName: existing.Name,
		Summary: "deleted LLM via platform assistant",
	})
	return encodeJSON(map[string]interface{}{
		"deleted": true,
		"id":      existing.ID.String(),
		"name":    existing.Name,
	})
}

func llmSummary(llm db.GratiaLLM) map[string]interface{} {
	out := map[string]interface{}{
		"id":        llm.ID.String(),
		"name":      llm.Name,
		"provider":  llm.Provider,
		"modelName": llm.ModelName,
		"enabled":   llm.Enabled,
		"type":      llmutil.TypeFromExtra(llm.Extra),
	}
	if llm.BaseURL.Valid && llm.BaseURL.String != "" {
		out["baseUrl"] = llm.BaseURL.String
	}
	if q := jsonBlobAPI(llm.TokenQuota); q != nil {
		out["tokenQuota"] = q
	}
	if llm.UpdatedAt.Valid {
		out["updatedAt"] = llm.UpdatedAt.Time.UTC().Format(timeRFC3339)
	}
	return out
}

func buildPlatformLLMExtra(typ string, extra map[string]interface{}, existing []byte) ([]byte, error) {
	root := map[string]interface{}{}
	if len(existing) > 0 {
		_ = json.Unmarshal(existing, &root)
	}
	for k, v := range extra {
		root[k] = v
	}
	t := llmutil.NormalizeType(typ)
	if typ == "" {
		t = llmutil.TypeFromExtra(existing)
	}
	env, _ := root["gm"].(map[string]interface{})
	if env == nil {
		// Migrate the legacy "sofia" envelope to "gm" and drop the old key.
		env, _ = root["sofia"].(map[string]interface{})
		delete(root, "sofia")
	}
	if env == nil {
		env = map[string]interface{}{}
	}
	env["type"] = t
	root["gm"] = env
	return json.Marshal(root)
}

func pgInt4(n int32) pgtype.Int4 {
	if n <= 0 {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: n, Valid: true}
}
