package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"gratia/internal/audit"
	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/httpx"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// ListSponsorCandidates returns enabled people who can be named accountable for an agent.
func ListSponsorCandidates(w http.ResponseWriter, r *http.Request) {
	rows, err := db.New(db.Pool).ListEnabledUsersBrief(r.Context())
	if err != nil {
		httpx.WriteInternalError(w, "handlers/sponsor", err)
		return
	}
	items := make([]map[string]string, 0, len(rows))
	for _, row := range rows {
		items = append(items, map[string]string{
			"id":    row.ID.String(),
			"email": row.Email,
			"name":  row.Name,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// SetAgentSponsorHandler names a new accountable person. It does not turn the agent back on.
func SetAgentSponsorHandler(w http.ResponseWriter, r *http.Request) {
	id, ok := parseAgentID(w, r)
	if !ok {
		return
	}
	var req struct {
		SponsorID string `json:"sponsor_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "invalid body")
		return
	}
	sponsorID, err := uuid.Parse(req.SponsorID)
	if err != nil {
		httpx.WriteError(w, http.StatusBadRequest, "sponsor_id required")
		return
	}
	ctx := r.Context()
	queries := db.New(db.Pool)
	user, err := queries.GetUserByID(ctx, sponsorID)
	if err != nil || !user.Enabled {
		httpx.WriteError(w, http.StatusBadRequest, "sponsor must be an enabled user")
		return
	}
	agent, err := queries.SetAgentSponsor(ctx, db.SetAgentSponsorParams{ID: id, SponsorID: sponsorID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			httpx.WriteError(w, http.StatusNotFound, "not found")
			return
		}
		httpx.WriteInternalError(w, "handlers/sponsor", err)
		return
	}
	audit.Record(ctx, queries, audit.Event{
		Action: "sponsor_transferred", ResourceType: "agent",
		ResourceID: agent.ID.String(), ResourceName: agent.Indicator,
		Summary: "sponsor set to " + user.Email,
	})
	writeAgentJSON(w, http.StatusOK, ctx, agent)
}

// assignCreatedSponsor replaces the inferred backfill with the caller, or an explicit sponsor.
func assignCreatedSponsor(ctx context.Context, q *db.Queries, agent db.GratiaAgent, explicit string) (db.GratiaAgent, error) {
	var sponsorID uuid.UUID
	if explicit != "" {
		id, err := uuid.Parse(explicit)
		if err != nil {
			return agent, errors.New("invalid sponsor_id")
		}
		user, err := q.GetUserByID(ctx, id)
		if err != nil || !user.Enabled {
			return agent, errors.New("sponsor must be an enabled user")
		}
		sponsorID = id
	} else if raw, err := auth.CurrentUserID(ctx); err == nil {
		sponsorID, _ = uuid.Parse(raw)
	}
	if sponsorID == uuid.Nil {
		return agent, nil
	}
	return q.SetAgentSponsor(ctx, db.SetAgentSponsorParams{ID: agent.ID, SponsorID: sponsorID})
}

func orphanSponsoredAgents(ctx context.Context, q *db.Queries, userID uuid.UUID) {
	if err := q.OrphanAgentsBySponsor(ctx, userID); err != nil {
		return
	}
	audit.Record(ctx, q, audit.Event{
		Action: "sponsor_orphaned", ResourceType: "user",
		ResourceID: userID.String(),
		Summary:    "agents paused because their sponsor was disabled",
	})
}

func userSponsorsAgents(ctx context.Context, userID uuid.UUID) (bool, error) {
	var n int64
	err := db.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM gratia.agents WHERE sponsor_id = $1`, userID).Scan(&n)
	return n > 0, err
}
