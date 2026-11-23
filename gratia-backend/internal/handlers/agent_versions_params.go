package handlers

import (
	"context"
	"strconv"
	"time"

	"gratia/internal/auth"
	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// Pure helpers for agent_versions.go (no http), unit-testable.

func parseInt32Param(raw string) (int32, error) {
	v, err := strconv.ParseInt(raw, 10, 32)
	if err != nil {
		return 0, err
	}
	return int32(v), nil
}

func itoaInt32(v int32) string {
	return strconv.FormatInt(int64(v), 10)
}

// currentUserUUIDNull resolves the authenticated user id from context.
func currentUserUUIDNull(ctx context.Context) uuid.NullUUID {
	if uid, err := auth.CurrentUserID(ctx); err == nil {
		if id, perr := uuid.Parse(uid); perr == nil {
			return uuid.NullUUID{UUID: id, Valid: true}
		}
	}
	return uuid.NullUUID{}
}

// numericToFloat64 converts a pg Numeric (avg pass rate) into *float64.
func numericToFloat64(n pgtype.Numeric) *float64 {
	if !n.Valid {
		return nil
	}
	f, err := n.Float64Value()
	if err != nil || !f.Valid {
		return nil
	}
	out := f.Float64
	return &out
}

// agentVersionListFromRows assembles the version list response (pure).
func agentVersionListFromRows(
	agent db.GratiaAgent,
	versions []db.GratiaAgentVersion,
	evalAgg map[int32]db.ListAgentVersionEvalsRow,
) agentVersionListResponse {
	out := agentVersionListResponse{
		AgentID:           agent.ID,
		LiveVersionNumber: agent.LiveVersionNumber,
		HasPendingDraft:   len(agent.DraftConfig) > 0,
		Versions:          make([]agentVersionJSON, 0, len(versions)),
	}
	if agent.DraftSavedAt.Valid {
		out.DraftSavedAt = agent.DraftSavedAt.Time.UTC().Format(time.RFC3339)
	}
	for _, v := range versions {
		j := agentVersionToJSON(v, false)
		if row, ok := evalAgg[v.VersionNumber]; ok {
			j.EvalRuns = row.RunCount
			j.AvgPassRate = numericToFloat64(row.AvgPassRate)
		}
		if v.VersionNumber == agent.LiveVersionNumber {
			out.CurrentLiveVersion = j
		}
		out.Versions = append(out.Versions, j)
	}
	return out
}
