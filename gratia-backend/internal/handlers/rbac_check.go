package handlers

import (
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/rbac"

	"github.com/google/uuid"
)

// requirePermission writes 401/403 unless the caller has the given permission.
func requirePermission(w http.ResponseWriter, r *http.Request, queries *db.Queries, code string) bool {
	userID, err := auth.CurrentUserID(r.Context())
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	id, err := uuid.Parse(userID)
	if err != nil {
		httpx.WriteError(w, http.StatusUnauthorized, "unauthorized")
		return false
	}
	svc := rbac.Shared(queries)
	ok, err := svc.HasPermission(r.Context(), id, code)
	if err != nil {
		httpx.WriteError(w, http.StatusInternalServerError, "authorization check failed")
		return false
	}
	if !ok {
		rbac.RecordDenial(r, queries, id, code, "")
		httpx.WriteError(w, http.StatusForbidden, "forbidden")
		return false
	}
	return true
}
