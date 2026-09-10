package handlers

import (
	"encoding/json"
	"net/http"
	"strconv"

	"gratia/internal/db"
	"gratia/internal/httpx"
)

func ListToolInvocations(w http.ResponseWriter, r *http.Request) {
	limit := int32(50)
	if raw := r.URL.Query().Get("limit"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 && n <= 500 {
			limit = int32(n)
		}
	}
	rows, err := db.New(db.Pool).ListToolInvocations(r.Context(), limit)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/tool_invocations", err)
		return
	}
	items := make([]ToolInvocationView, 0, len(rows))
	for _, row := range rows {
		items = append(items, toolInvocationViewFromRow(row))
	}
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(items)
}
