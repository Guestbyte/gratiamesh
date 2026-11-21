package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/llmcatalog"
	"gratia/internal/llmgateway"
	"gratia/internal/setupwizard"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const setupAssistantIndicator = "gratia-assistant"

type setupBaseModelRequest struct {
	ProviderName  string `json:"provider_name"`
	ProviderKind  string `json:"provider_kind"`
	Upstream      string `json:"upstream"`
	APIKey        string `json:"api_key"`
	ModelName     string `json:"model_name"`
	AzureEndpoint string `json:"azure_endpoint,omitempty"` // Foundry / Azure OpenAI resource URL
}

// GetSetup reports wizard progress for the signed-in administrator.
func GetSetup(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	st, err := queries.GetSetupState(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/setup", err)
		return
	}
	still, err := auth.DefaultAdminPasswordStillSet(ctx, queries)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/setup", err)
		return
	}
	intent := map[string]any{}
	if len(st.SetupIntent) > 0 {
		_ = json.Unmarshal(st.SetupIntent, &intent)
	}
	assistantID := ""
	assistantReady := false
	if agent, aerr := queries.GetAgentByIndicator(ctx, setupAssistantIndicator); aerr == nil {
		assistantID = agent.ID.String()
		assistantReady = agent.LLMID.Valid
	}
	modelAccepted, _ := intent["model_accepted"].(bool)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"setup_required":      !st.SetupCompletedAt.Valid,
		"password_is_default": still,
		"assistant_ready":     assistantReady,
		"model_accepted":      modelAccepted,
		"assistant_id":        assistantID,
		"intent":              intent,
	})
}

// PostSetupBaseModel saves a provider, checks the capability bar, probes the
// chat model, and binds it to gratia-assistant.
func PostSetupBaseModel(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	var req setupBaseModelRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	req.ProviderName = llmgateway.BifrostProviderName(strings.TrimSpace(req.ProviderName))
	req.ModelName = strings.TrimSpace(req.ModelName)
	req.ProviderKind = normalizeLLMProviderKind(req.ProviderKind, req.ProviderName)
	req.AzureEndpoint = strings.TrimRight(strings.TrimSpace(req.AzureEndpoint), "/")
	if req.ProviderName == "" || req.ModelName == "" || strings.TrimSpace(req.APIKey) == "" {
		httpx.WriteError(w, http.StatusBadRequest, "provider_name, model_name and api_key are required")
		return
	}
	if !isValidLLMProviderKind(req.ProviderKind) {
		httpx.WriteError(w, http.StatusBadRequest, "invalid provider kind")
		return
	}
	// Azure / Foundry first-run always goes through Bifrost (no direct route yet).
	if req.ProviderKind == "azure" {
		req.Upstream = llmgateway.UpstreamBifrost
		if req.AzureEndpoint == "" {
			httpx.WriteError(w, http.StatusBadRequest, "azure_endpoint is required for kind azure")
			return
		}
	}
	upstream := llmgateway.UpstreamDirect
	if strings.TrimSpace(req.Upstream) != "" {
		upstream = strings.TrimSpace(req.Upstream)
	}
	if err := llmgateway.ValidateProviderUpstream(req.ProviderKind, upstream); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	req.Upstream = upstream
	still, err := auth.DefaultAdminPasswordStillSet(ctx, queries)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/setup", err)
		return
	}
	if still {
		httpx.WriteError(w, http.StatusConflict, "change the default password before adding a model")
		return
	}

	provider, err := upsertSetupProvider(ctx, queries, req)
	if err != nil {
		writeSetupProviderError(w, err)
		return
	}
	directRoute := llmgateway.NormalizeUpstreamPublic(provider.Upstream) == llmgateway.UpstreamDirect
	client, ok := llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase()).(*llmgateway.BifrostClient)
	if !directRoute {
		if !ok || client == nil {
			httpx.WriteError(w, http.StatusBadGateway, "bifrost client not available")
			return
		}
		if _, err := client.Reconcile(ctx, queries, provider.ID); err != nil {
			httpx.WriteError(w, http.StatusBadGateway, "provider sync failed")
			return
		}
	}

	llm, created, err := ensureSetupLLM(ctx, queries, req)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/setup", err)
		return
	}
	if err := llmgateway.NewLLMSyncer().AfterCreate(ctx, queries, llm); err != nil && !directRoute {
		discardSetupLLM(ctx, queries, llm, created)
		httpx.WriteError(w, http.StatusBadGateway, "bifrost sync failed")
		return
	}

	var (
		reasons        []string
		needsToolProbe bool
	)
	if req.ProviderKind == "azure" {
		// Foundry / Azure OpenAI deployments are often missing from Bifrost
		// catalog metadata. Gate on live chat + tool probes instead.
		reasons, needsToolProbe = setupwizard.Evaluate(setupwizard.AzureLiveProbeSnapshot())
	} else {
		var upstreamModel llmgateway.UpstreamModel
		if directRoute {
			route, rerr := llmgateway.ResolveLLMUpstreamRoute(ctx, queries, llm)
			if rerr != nil {
				discardSetupLLM(ctx, queries, llm, created)
				httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
					"ok": false, "reasons": []string{rerr.Error()},
				})
				return
			}
			dc, dok := route.Gateway.(*llmgateway.BifrostClient)
			if !dok || dc == nil {
				discardSetupLLM(ctx, queries, llm, created)
				httpx.WriteError(w, http.StatusBadGateway, "direct upstream client not available")
				return
			}
			upstreamModel, err = dc.FindCatalogModel(ctx, req.ModelName)
		} else {
			if !ok || client == nil {
				discardSetupLLM(ctx, queries, llm, created)
				httpx.WriteError(w, http.StatusBadGateway, "bifrost client not available")
				return
			}
			upstreamModel, err = findSetupUpstreamModel(ctx, client, req.ProviderName, req.ModelName)
		}
		if err != nil {
			discardSetupLLM(ctx, queries, llm, created)
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"ok":      false,
				"reasons": []string{err.Error()},
			})
			return
		}
		caps := llmcatalog.InferCapabilities(upstreamModel.SupportedParams, upstreamModel.InputModalities, upstreamModel.ArchitectureModality)
		snap := setupwizard.Snapshot{
			Embeddings:    caps.Embeddings || strings.Contains(strings.ToLower(upstreamModel.ArchitectureModality), "embed"),
			Vision:        setupwizard.VisionFromModality(upstreamModel.ArchitectureModality, upstreamModel.InputModalities),
			ContextLength: upstreamModel.ContextLength,
			Tools:         caps.Tools,
			ParamsPresent: upstreamModel.SupportedParams != nil,
		}
		reasons, needsToolProbe = setupwizard.Evaluate(snap)
	}
	if len(reasons) > 0 {
		discardSetupLLM(ctx, queries, llm, created)
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "reasons": reasons})
		return
	}

	started := time.Now()
	probeClient := client
	if probeClient == nil {
		probeClient, _ = llmgateway.NewBifrostClient(llmgateway.BifrostHTTPBase()).(*llmgateway.BifrostClient)
	}
	if err := probeClient.ProbeLLM(ctx, queries, llm, false); err != nil {
		discardSetupLLM(ctx, queries, llm, created)
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":      false,
			"reasons": []string{llmgateway.FriendlyProbeError(err, false)},
		})
		return
	}
	elapsed := time.Since(started)
	if elapsed > setupwizard.MaxProbeLatency {
		discardSetupLLM(ctx, queries, llm, created)
		httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"ok":      false,
			"reasons": []string{fmt.Sprintf("probe took %dms, above the 20000ms limit", elapsed.Milliseconds())},
		})
		return
	}
	if needsToolProbe {
		if err := probeClient.ProbeToolCalling(ctx, llm); err != nil {
			discardSetupLLM(ctx, queries, llm, created)
			httpx.WriteJSON(w, http.StatusUnprocessableEntity, map[string]any{
				"ok":      false,
				"reasons": []string{"tool-calling probe failed: " + llmgateway.FriendlyProbeError(err, false)},
			})
			return
		}
	}

	n, err := queries.SetAgentLLMByIndicator(ctx, db.SetAgentLLMByIndicatorParams{
		Indicator: setupAssistantIndicator,
		LLMID:     uuid.NullUUID{UUID: llm.ID, Valid: true},
	})
	if err != nil || n == 0 {
		discardSetupLLM(ctx, queries, llm, created)
		httpx.WriteError(w, http.StatusInternalServerError, "assistant agent is not provisioned")
		return
	}
	if err := finishSetupAfterModel(ctx, queries, req.ModelName); err != nil {
		httpx.WriteInternalError(w, "handlers/setup", err)
		return
	}
	agent, _ := queries.GetAgentByIndicator(ctx, setupAssistantIndicator)
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"llm_id":       llm.ID.String(),
		"latency_ms":   elapsed.Milliseconds(),
		"assistant_id": agent.ID.String(),
	})
}

// PostSetupComplete stores the accepted primary use and plan and closes the wizard.
func PostSetupComplete(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	var body struct {
		PrimaryUse string `json:"primary_use"`
		Plan       string `json:"plan"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	body.PrimaryUse = strings.TrimSpace(body.PrimaryUse)
	body.Plan = strings.TrimSpace(body.Plan)
	if body.PrimaryUse == "" || body.Plan == "" {
		httpx.WriteError(w, http.StatusBadRequest, "primary_use and plan are required")
		return
	}
	still, err := auth.DefaultAdminPasswordStillSet(ctx, queries)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/setup", err)
		return
	}
	if still {
		httpx.WriteError(w, http.StatusConflict, "change the default password before finishing setup")
		return
	}
	agent, err := queries.GetAgentByIndicator(ctx, setupAssistantIndicator)
	if err != nil || !agent.LLMID.Valid {
		httpx.WriteError(w, http.StatusConflict, "bind a base model before finishing setup")
		return
	}
	intent, err := json.Marshal(setupCompletionIntent(ctx, queries, body.PrimaryUse, body.Plan))
	if err != nil {
		httpx.WriteInternalError(w, "handlers/setup", err)
		return
	}
	if err := queries.SaveSetupState(ctx, db.SaveSetupStateParams{
		SetupCompletedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		SetupIntent:      intent,
	}); err != nil {
		httpx.WriteInternalError(w, "handlers/setup", err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func finishSetupAfterModel(ctx context.Context, queries *db.Queries, modelName string) error {
	st, err := queries.GetSetupState(ctx)
	if err != nil {
		return err
	}
	intent := map[string]any{}
	if len(st.SetupIntent) > 0 {
		_ = json.Unmarshal(st.SetupIntent, &intent)
	}
	intent["model_accepted"] = true
	intent["model_name"] = modelName
	raw, err := json.Marshal(intent)
	if err != nil {
		return err
	}
	return queries.SaveSetupState(ctx, db.SaveSetupStateParams{
		SetupCompletedAt: pgtype.Timestamptz{Time: time.Now().UTC(), Valid: true},
		SetupIntent:      raw,
	})
}

func setupCompletionIntent(ctx context.Context, queries *db.Queries, primaryUse, plan string) map[string]any {
	out := map[string]any{
		"primary_use": primaryUse,
		"plan":        plan,
	}
	st, err := queries.GetSetupState(ctx)
	if err != nil || len(st.SetupIntent) == 0 {
		return out
	}
	prev := map[string]any{}
	if json.Unmarshal(st.SetupIntent, &prev) != nil {
		return out
	}
	if accepted, _ := prev["model_accepted"].(bool); accepted {
		out["model_accepted"] = true
	}
	if name, _ := prev["model_name"].(string); name != "" {
		out["model_name"] = name
	}
	return out
}

func upsertSetupProvider(ctx context.Context, queries *db.Queries, req setupBaseModelRequest) (db.GratiaLLMProvider, error) {
	apiKey, apiKeyEnc, err := llmgateway.SealAPIKey(req.APIKey)
	if err != nil {
		return db.GratiaLLMProvider{}, err
	}
	configJSON, err := encodeLLMProviderConfig(setupProviderConfig(req))
	if err != nil {
		return db.GratiaLLMProvider{}, err
	}
	existing, err := queries.GetLLMProviderByName(ctx, req.ProviderName)
	if err != nil {
		if !errors.Is(err, pgx.ErrNoRows) {
			return db.GratiaLLMProvider{}, err
		}
		row, cerr := queries.CreateLLMProvider(ctx, db.CreateLLMProviderParams{
			Name:      req.ProviderName,
			Kind:      req.ProviderKind,
			Config:    configJSON,
			Enabled:   true,
			APIKey:    apiKey,
			APIKeyEnc: apiKeyEnc,
			Upstream:  llmgateway.NormalizeUpstreamPublic(req.Upstream),
		})
		if cerr != nil {
			return db.GratiaLLMProvider{}, cerr
		}
		afterLLMProviderCredentialChange(ctx, queries)
		return row, nil
	}
	row, err := queries.UpdateLLMProvider(ctx, db.UpdateLLMProviderParams{
		ID:        existing.ID,
		Name:      existing.Name,
		Kind:      req.ProviderKind,
		Config:    configJSON,
		Enabled:   true,
		APIKey:    apiKey,
		APIKeyEnc: apiKeyEnc,
		Upstream:  llmgateway.NormalizeUpstreamPublic(req.Upstream),
	})
	if err != nil {
		return db.GratiaLLMProvider{}, err
	}
	afterLLMProviderCredentialChange(ctx, queries)
	return row, nil
}

// setupProviderConfig stores Azure Foundry endpoint + deployment alias map on
// the shared provider credential (consumed by azure_key_config sync).
func setupProviderConfig(req setupBaseModelRequest) map[string]interface{} {
	if req.ProviderKind != "azure" || req.AzureEndpoint == "" {
		return nil
	}
	return map[string]interface{}{
		"base_url": req.AzureEndpoint,
		"azure_deployments": map[string]string{
			req.ModelName: req.ModelName,
		},
	}
}

func ensureSetupLLM(ctx context.Context, queries *db.Queries, req setupBaseModelRequest) (db.GratiaLLM, bool, error) {
	name := setupLLMName(req.ModelName)
	if existing, err := queries.GetLLMByName(ctx, name); err == nil {
		if existing.Provider == req.ProviderName && existing.ModelName == req.ModelName {
			return existing, false, nil
		}
		name = name + "-" + uuid.NewString()[:8]
	}
	llmReq := LLMRequest{
		Name:      name,
		Provider:  req.ProviderName,
		ModelName: req.ModelName,
		Type:      llmTypeChat,
		Enabled:   true,
	}
	if req.ProviderKind == "azure" && req.AzureEndpoint != "" {
		llmReq.BaseURL = req.AzureEndpoint
		llmReq.Extra = map[string]interface{}{
			"azure_deployments": map[string]string{req.ModelName: req.ModelName},
		}
	}
	extra, err := buildLLMExtraJSON(llmReq, nil)
	if err != nil {
		return db.GratiaLLM{}, false, err
	}
	params, err := buildCreateLLMParams(llmReq, extra)
	if err != nil {
		return db.GratiaLLM{}, false, err
	}
	llm, err := queries.CreateLLM(ctx, params)
	if err != nil {
		return db.GratiaLLM{}, false, err
	}
	return llm, true, nil
}

func discardSetupLLM(ctx context.Context, queries *db.Queries, llm db.GratiaLLM, created bool) {
	if !created {
		return
	}
	_ = llmgateway.NewLLMSyncer().AfterDelete(ctx, llm)
	_ = queries.DeleteLLM(ctx, llm.ID)
}

func findSetupUpstreamModel(ctx context.Context, client *llmgateway.BifrostClient, provider, modelName string) (llmgateway.UpstreamModel, error) {
	want := strings.ToLower(strings.TrimSpace(modelName))
	token := ""
	for page := 0; page < 20; page++ {
		out, err := client.ListUpstreamModels(ctx, provider, 100, token)
		if err != nil {
			return llmgateway.UpstreamModel{}, fmt.Errorf("provider catalog is unavailable")
		}
		for _, m := range out.Models {
			if strings.EqualFold(m.ModelName, want) || strings.EqualFold(m.ID, want) || strings.EqualFold(m.Name, want) {
				return m, nil
			}
		}
		if out.NextPageToken == "" || out.NextPageToken == token {
			break
		}
		token = out.NextPageToken
	}
	return llmgateway.UpstreamModel{}, fmt.Errorf("model %q is not in the provider catalog", modelName)
}

func setupLLMName(model string) string {
	var b strings.Builder
	b.WriteString("setup-")
	prevDash := false
	for _, r := range strings.ToLower(model) {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
			prevDash = false
		default:
			if !prevDash {
				b.WriteByte('-')
				prevDash = true
			}
		}
		if b.Len() >= 80 {
			break
		}
	}
	name := strings.Trim(b.String(), "-")
	if name == "setup" || name == "" {
		return "setup-base"
	}
	return name
}

func writeSetupProviderError(w http.ResponseWriter, err error) {
	if db.IsUniqueViolation(err) {
		httpx.WriteError(w, http.StatusConflict, "provider already exists")
		return
	}
	httpx.WriteInternalError(w, "handlers/setup", err)
}
