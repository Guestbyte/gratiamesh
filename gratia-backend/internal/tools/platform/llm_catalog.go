package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/db"
	"gratia/internal/jobqueue"
	"gratia/internal/llmcatalog"
	"gratia/internal/llmgateway"
)

func init() {
	register("llms.catalog", actionListLLMCatalog)
	register("llms.catalog.get", actionGetLLMCatalogEntry)
	register("llms.analyze", actionAnalyzeLLM)
	register("llms.recommendations", actionLLMRecommendations)
	register("llms.sync_status", actionLLMSyncStatus)
	register("llms.reconcile", actionReconcileLLMs)
}

func catalogSvc() *llmcatalog.Service {
	return llmcatalog.NewService(llmgateway.NewBifrostClient(""))
}

func actionListLLMCatalog(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Provider   string `json:"provider"`
		Query      string `json:"q"`
		Capability string `json:"capability"`
		Registered *bool  `json:"registered"`
		PageSize   int    `json:"page_size"`
		PageToken  string `json:"page_token"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	res, err := catalogSvc().List(ctx, queries, llmcatalog.ListParams{
		Provider:   params.Provider,
		Query:      params.Query,
		Capability: params.Capability,
		Registered: params.Registered,
		PageSize:   params.PageSize,
		PageToken:  params.PageToken,
	})
	if err != nil {
		return "", err
	}
	return encodeJSON(res)
}

func actionGetLLMCatalogEntry(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		Provider  string `json:"provider"`
		ModelName string `json:"model_name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	entry, err := catalogSvc().Get(ctx, queries, params.Provider, params.ModelName)
	if err != nil {
		return "", err
	}
	return encodeJSON(entry)
}

func actionAnalyzeLLM(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	var params struct {
		ID   string `json:"id"`
		Name string `json:"name"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	llm, err := resolveLLM(ctx, queries, strings.TrimSpace(params.ID), strings.TrimSpace(params.Name))
	if err != nil {
		return "", err
	}
	res, err := llmcatalog.AnalyzeRegisteredLLM(ctx, queries, llm)
	if err != nil {
		return "", err
	}
	return encodeJSON(res)
}

func actionLLMRecommendations(_ context.Context, _ *db.Queries, _ json.RawMessage) (string, error) {
	return encodeJSON(map[string]interface{}{"use_cases": llmcatalog.Recommendations()})
}

func actionLLMSyncStatus(ctx context.Context, queries *db.Queries, _ json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	llms, err := queries.ListLLMs(ctx)
	if err != nil {
		return "", err
	}
	syncRows, err := queries.ListBifrostSyncStatesByEntityType(ctx, "llm")
	if err != nil {
		return "", err
	}
	syncByID := map[string]db.GratiaBifrostSyncState{}
	for _, s := range syncRows {
		syncByID[s.EntityID.String()] = s
	}
	items := make([]map[string]interface{}, 0, len(llms))
	for _, llm := range llms {
		item := map[string]interface{}{
			"llm_id":     llm.ID.String(),
			"llm_name":   llm.Name,
			"provider":   llm.Provider,
			"model_name": llm.ModelName,
			"enabled":    llm.Enabled,
		}
		if st, ok := syncByID[llm.ID.String()]; ok {
			item["sync_status"] = st.SyncStatus
			if st.BifrostName.Valid {
				item["bifrost_name"] = st.BifrostName.String
			}
			if st.LastSyncedAt.Valid {
				item["last_synced_at"] = st.LastSyncedAt.Time.UTC().Format(timeRFC3339)
			}
			if st.ErrorMessage.Valid {
				item["error_message"] = st.ErrorMessage.String
			}
		} else {
			item["sync_status"] = "unknown"
		}
		items = append(items, item)
	}
	return encodeJSON(map[string]interface{}{"count": len(items), "items": items})
}

func actionReconcileLLMs(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requireAdmin(ctx, queries); err != nil {
		return "", err
	}
	var params struct {
		Confirm bool `json:"confirm"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	if err := requireConfirm(params.Confirm, "llms.reconcile"); err != nil {
		return "", err
	}
	if err := jobqueue.Enqueue(ctx, queries, "ReconcileBifrostJob", map[string]string{}, 2); err != nil {
		return "", fmt.Errorf("enqueue reconcile: %w", err)
	}
	return encodeJSON(map[string]interface{}{"queued": true, "job_kind": "ReconcileBifrostJob"})
}
