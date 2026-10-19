package handlers

import (
	"errors"
	"net/http"
	"regexp"

	"gratia/internal/db"
	"gratia/internal/httpx"
	"gratia/internal/resourceacl"

	"github.com/google/uuid"
)

// errResourceRestricted is returned when an allow-list hides an agent or collection.
var errResourceRestricted = errors.New("resource restricted")

var (
	agentResourcePath     = regexp.MustCompile(`^/api/v1/agents/([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})(?:/|$)`)
	knowledgeResourcePath = regexp.MustCompile(`^/api/v1/knowledge/([0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})(?:/|$)`)
)

// GuardResourcePath enforces an allow-list after authentication.
// Routes without a resource id, and missing rows, fall through to the handler.
func GuardResourcePath(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if db.Pool == nil {
			next.ServeHTTP(w, r)
			return
		}
		q := db.New(db.Pool)
		if m := agentResourcePath.FindStringSubmatch(r.URL.Path); m != nil {
			id, err := uuid.Parse(m[1])
			if err == nil {
				agent, err := q.GetAgentByID(r.Context(), id)
				if err == nil {
					if !writeIfRestricted(w, r, q, resourceacl.TypeAgent, agent.ID, agent.SponsorID) {
						return
					}
				}
			}
		}
		if m := knowledgeResourcePath.FindStringSubmatch(r.URL.Path); m != nil {
			id, err := uuid.Parse(m[1])
			if err == nil {
				row, err := q.GetKnowledgeByID(r.Context(), id)
				if err == nil {
					owner := uuid.Nil
					if row.OwnerUserID.Valid {
						owner = row.OwnerUserID.UUID
					}
					if !writeIfRestricted(w, r, q, resourceacl.TypeKnowledge, row.ID, owner) {
						return
					}
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func writeIfRestricted(w http.ResponseWriter, r *http.Request, q *db.Queries, resourceType string, resourceID, principal uuid.UUID) bool {
	ok, err := resourceacl.Visible(r.Context(), q, resourceType, resourceID, principal)
	if err != nil {
		httpx.WriteInternalError(w, "handlers/acl", err)
		return false
	}
	if !ok {
		httpx.WriteError(w, http.StatusForbidden, "resource restricted")
		return false
	}
	return true
}

func chatTargetHTTPStatus(err error) int {
	if errors.Is(err, errResourceRestricted) {
		return http.StatusForbidden
	}
	return http.StatusBadRequest
}
