package handlers

import (
	"context"
	"net/http"
	"strings"

	"gratia/internal/dataproducts"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/logging"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

func requireDPProduction(w http.ResponseWriter, dp db.GratiaDataProduct) bool {
	if dataproducts.IsProductionStatus(dp.Status) {
		return true
	}
	httpx.WriteJSON(w, http.StatusConflict, map[string]any{
		"error":        "data product not in production",
		"code":         "data_product_not_in_production",
		"status":       dp.Status,
		"data_product": dp.Name,
	})
	return false
}

type dpSearchRequest struct {
	Query string `json:"query"`
	TopK  int    `json:"top_k,omitempty"`
	SQL   string `json:"sql,omitempty"`
	Limit int    `json:"limit,omitempty"`
}

// SearchDataProduct POST /api/v1/data-products/{id}/search
func SearchDataProduct(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid data product id")
		return
	}
	q := db.New(db.Pool)
	dp, err := q.GetDataProductByID(ctx, id)
	if err != nil {
		httpx.WriteError(w, http.StatusNotFound, "data product not found")
		return
	}
	if !requireDPReadAccess(w, r, q, dp) || !requireDPProduction(w, dp) || !requireDPConsumptionAllowed(w, dp) {
		return
	}
	var req dpSearchRequest
	if !decodeRecordJSON(w, r, &req) {
		return
	}
	out, status := runDPSearch(ctx, q, dp, req, "api")
	httpx.WriteJSON(w, status, out)
}

func runDPSearch(ctx context.Context, q *db.Queries, dp db.GratiaDataProduct, req dpSearchRequest, channel string) (map[string]any, int) {
	query := strings.TrimSpace(req.Query)
	sql := strings.TrimSpace(req.SQL)
	if query == "" && sql == "" {
		return map[string]any{"error": "query or sql required"}, http.StatusBadRequest
	}
	if sql != "" && dp.SourceType != "sql_query" {
		return map[string]any{"error": "data product is not a sql_query source"}, http.StatusBadRequest
	}

	out := map[string]any{}
	rowCount := 0
	if sql != "" {
		maxLimit, tool := 500, "dp_query"
		if channel == "mcp" {
			maxLimit, tool = 200, "mcp_sql_query"
		}
		lim := req.Limit
		if lim <= 0 || lim > maxLimit {
			lim = 50
		}
		parsed, meta, status, errMsg := runSQLDataProductQuery(ctx, q, dp, sql, lim, tool)
		if errMsg != "" {
			return map[string]any{"error": errMsg}, status
		}
		if status >= 400 {
			return map[string]any{"result": parsed, "trace": meta}, status
		}
		m, ok := parsed.(map[string]any)
		if !ok {
			return map[string]any{"error": "invalid sql result"}, http.StatusInternalServerError
		}
		rows, _ := m["rows"].([]any)
		rowCount = len(rows)
		out["rows"] = m["rows"]
		out["columns"] = m["columns"]
		out["result"] = parsed
		out["trace"] = meta
	}

	res, err := dataproducts.SearchDPKnowledge(ctx, q, dp, query, req.TopK)
	if err != nil {
		logging.Errorf("[handlers/dp-search] dp=%s: %v", dp.ID, err)
		return map[string]any{"error": "data product knowledge search failed"}, http.StatusServiceUnavailable
	}
	out["chunks"] = res.Chunks
	out["knowledge_sources"] = res.KnowledgeSources
	dataproducts.AuditDPSearch(ctx, q, dp.ID, channel, res, rowCount, query != "")
	return out, http.StatusOK
}
