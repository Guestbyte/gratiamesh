package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/jobs"
	"gratia/internal/llmcatalog"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
)

func catalogService() *llmcatalog.Service {
	return llmcatalog.NewService(llmgateway.NewBifrostClient(""))
}

// ListLLMCatalog returns upstream models from Bifrost enriched with Gratia guidance.
func ListLLMCatalog(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	pageSize, _ := strconv.Atoi(q.Get("page_size"))
	if pageSize <= 0 {
		pageSize, _ = strconv.Atoi(q.Get("limit"))
	}
	var registered *bool
	if raw := strings.TrimSpace(q.Get("registered")); raw != "" {
		v := raw == "true" || raw == "1"
		registered = &v
	}
	res, err := catalogService().List(ctx, db.New(db.Pool), llmcatalog.ListParams{
		Provider:   q.Get("provider"),
		Query:      q.Get("q"),
		Capability: q.Get("capability"),
		Registered: registered,
		PageSize:   pageSize,
		PageToken:  q.Get("page_token"),
	})
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_catalog", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}

// GetLLMCatalogEntry returns one upstream model entry.
func GetLLMCatalogEntry(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	qry := r.URL.Query()
	provider := qry.Get("provider")
	modelName := qry.Get("model_name")
	if modelName == "" {
		modelName = qry.Get("model")
	}
	if provider == "" || modelName == "" {
		httpx.WriteError(w, http.StatusBadRequest, "provider and model_name are required")
		return
	}
	entry, err := catalogService().Get(ctx, db.New(db.Pool), provider, modelName)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_catalog", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(entry)
}

// ListLLMRecommendations returns the curated use-case matrix.
func ListLLMRecommendations(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"use_cases": llmcatalog.Recommendations(),
	})
}

type llmSyncStatusRow struct {
	LLMID        string  `json:"llm_id"`
	LLMName      string  `json:"llm_name"`
	Provider     string  `json:"provider"`
	ModelName    string  `json:"model_name"`
	Enabled      bool    `json:"enabled"`
	SyncStatus   string  `json:"sync_status"`
	BifrostName  string  `json:"bifrost_name,omitempty"`
	LastSyncedAt *string `json:"last_synced_at,omitempty"`
	ErrorMessage string  `json:"error_message,omitempty"`
}

// ListLLMSyncStatus returns Gratia LLM rows with Bifrost sync state (read-only mirror).
func ListLLMSyncStatus(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	llms, err := queries.ListLLMs(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_catalog", err)
		return
	}
	syncRows, err := queries.ListBifrostSyncStatesByEntityType(ctx, "llm")
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_catalog", err)
		return
	}
	syncByID := map[string]db.GratiaBifrostSyncState{}
	for _, s := range syncRows {
		syncByID[s.EntityID.String()] = s
	}
	out := make([]llmSyncStatusRow, 0, len(llms))
	for _, llm := range llms {
		row := llmSyncStatusRow{
			LLMID:     llm.ID.String(),
			LLMName:   llm.Name,
			Provider:  llm.Provider,
			ModelName: llm.ModelName,
			Enabled:   llm.Enabled,
		}
		if st, ok := syncByID[llm.ID.String()]; ok {
			row.SyncStatus = st.SyncStatus
			if st.BifrostName.Valid {
				row.BifrostName = st.BifrostName.String
			}
			if st.LastSyncedAt.Valid {
				ts := st.LastSyncedAt.Time.UTC().Format("2006-01-02T15:04:05Z")
				row.LastSyncedAt = &ts
			}
			if st.ErrorMessage.Valid {
				row.ErrorMessage = st.ErrorMessage.String
			}
		} else {
			row.SyncStatus = "unknown"
		}
		out = append(out, row)
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{"items": out, "count": len(out)})
}

// ReconcileLLMs enqueues a Bifrost reconcile job (Gratia → Bifrost sync).
func ReconcileLLMs(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	if err := jobs.EnqueueReconcileBifrost(ctx, queries, 2); err != nil {
		httpx.WriteInternalError(w, "handlers/llm_catalog", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]interface{}{
		"queued":  true,
		"jobKind": jobs.KindReconcileBifrost,
	})
}

// AnalyzeLLM returns structured use-case suggestions for one registered LLM.
func AnalyzeLLM(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	qry := r.URL.Query()
	name := strings.TrimSpace(qry.Get("name"))
	idStr := strings.TrimSpace(qry.Get("id"))
	if name == "" && idStr == "" {
		httpx.WriteError(w, http.StatusBadRequest, "name or id is required")
		return
	}
	queries := db.New(db.Pool)
	var llm db.GratiaLLM
	var err error
	if idStr != "" {
		id, parseErr := uuid.Parse(idStr)
		if parseErr != nil {
			httpx.WriteError(w, http.StatusBadRequest, "invalid id")
			return
		}
		llm, err = queries.GetLLMByID(ctx, id)
	} else {
		llm, err = queries.GetLLMByName(ctx, name)
	}
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "llm not found")
		return
	}
	res, err := llmcatalog.AnalyzeRegisteredLLM(ctx, queries, llm)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/llm_catalog", err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
