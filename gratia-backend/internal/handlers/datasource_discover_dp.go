package handlers

import (
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/sqlaccess"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type discoverDPRequest struct {
	Schemas      []string `json:"schemas,omitempty"`
	IncludeViews *bool    `json:"include_views,omitempty"`
	DryRun       bool     `json:"dry_run,omitempty"`
}

func DiscoverDatasourceDataProducts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	dsID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid datasource id")
		return
	}

	var req discoverDPRequest
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&req)
	}
	includeViews := true
	if req.IncludeViews != nil {
		includeViews = *req.IncludeViews
	}

	q := db.New(db.Pool)
	ds, err := q.GetDatasourceByID(ctx, dsID)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "datasource not found")
		return
	}

	res, err := sqlaccess.DiscoverSQLDataProducts(ctx, q, ds, sqlaccess.DiscoverSQLOptions{
		Schemas:      req.Schemas,
		IncludeViews: includeViews,
		DryRun:       req.DryRun,
	})
	if err != nil {
		if errors.Is(err, sqlaccess.ErrDiscoverBadRequest) {
			httpx.WriteError(w, http.StatusBadRequest, err.Error())
			return
		}
		httpx.WriteError(w, http.StatusBadGateway, err.Error())
		return
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(res)
}
