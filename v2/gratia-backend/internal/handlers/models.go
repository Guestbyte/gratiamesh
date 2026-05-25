package handlers

import (
	"encoding/json"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/httpx"
)

type openAIModelItem struct {
	ID     string `json:"id"`
	Object string `json:"object"`
}

// ListModels returns enabled GratiaMesh LLMs (id = llm.name) for chat; falls back to Bifrost if none.
func ListModels(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	queries := db.New(db.Pool)
	llms, err := queries.ListLLMs(ctx)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/models", err)
		return
	}

	data := make([]openAIModelItem, 0)
	for _, l := range llms {
		if !l.Enabled {
			continue
		}
		data = append(data, openAIModelItem{ID: l.Name, Object: "model"})
	}
	if len(data) > 0 {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]interface{}{"data": data})
		return
	}

	resp, err := bifrostAPI(http.MethodGet, "/v1/models", nil)
	writeProxy(w, resp, err)
}

func ListBaseModels(w http.ResponseWriter, r *http.Request) {
	path := "/api/models/base"
	if raw := r.URL.RawQuery; raw != "" {
		path = path + "?" + raw
	}
	resp, err := bifrostAPI(http.MethodGet, path, nil)
	writeProxy(w, resp, err)
}
