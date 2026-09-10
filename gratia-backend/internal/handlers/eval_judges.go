package handlers

import (
	"net/http"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/httpx"
)

// ListEvalJudges GET /api/v1/eval/judges
func ListEvalJudges(w http.ResponseWriter, r *http.Request) {
	queries := db.New(db.Pool)
	if _, ok := requireAdmin(w, r, queries); !ok {
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"items": eval.JudgeCatalog(),
	})
}
