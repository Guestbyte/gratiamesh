package rbac

import (
	"log/slog"
	"net/http"

	"gratia/internal/alerts"
	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/webhooks"

	"github.com/google/uuid"
)

// RequirePermission denies with 403 unless the authenticated user has code.
// Must run after auth middleware that sets CurrentUserID.
func RequirePermission(svc *Service, queries *db.Queries, code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			userID, err := auth.CurrentUserID(r.Context())
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}
			id, err := uuid.Parse(userID)
			if err != nil {
				httpx.WriteError(w, http.StatusUnauthorized, "Unauthorized")
				return
			}
			ok, err := svc.HasPermission(r.Context(), id, code)
			if err != nil {
				slog.Error("rbac permission check failed",
					"user_id", userID,
					"permission", code,
					"path", r.URL.Path,
					"method", r.Method,
					"err", err,
				)
				httpx.WriteError(w, http.StatusInternalServerError, "authorization check failed")
				return
			}
			if !ok {
				RecordDenial(r, queries, id, code, "")
				httpx.WriteError(w, http.StatusForbidden, "forbidden")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// RecordDenial logs every RBAC 403; persists audit + EventRbacDenied when sensitive.
func RecordDenial(r *http.Request, queries *db.Queries, userID uuid.UUID, permission, tool string) {
	path := ""
	method := ""
	if r != nil {
		path = r.URL.Path
		method = r.Method
	}
	attrs := []any{
		"user_id", userID.String(),
		"permission", permission,
		"path", path,
		"method", method,
		"status", http.StatusForbidden,
	}
	if tool != "" {
		attrs = append(attrs, "tool", tool)
	}
	slog.Warn("rbac denied", attrs...)

	if !IsSensitiveDenial(permission, method) {
		return
	}
	detail := map[string]interface{}{
		"permission": permission,
		"path":       path,
		"method":     method,
	}
	if tool != "" {
		detail["tool"] = tool
	}
	audit.Record(r.Context(), queries, audit.Event{
		Action:       "rbac.denied",
		ResourceType: ResourceTypeFromPermission(permission),
		Summary:      "permission denied: " + permission,
		Detail:       detail,
		SkipOutbound: true,
	})
	webhooks.EmitRbacDenied(r.Context(), userID.String(), permission, path, method, tool)
	alerts.MaybeRbacDenied(r.Context(), queries, userID.String(), permission, path, method, tool)
}
