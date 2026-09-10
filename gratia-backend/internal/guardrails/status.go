package guardrails

import (
	"context"
	"fmt"
	"math"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// QuotaStatus is the current-window usage for one subject with an effective limit.
type QuotaStatus struct {
	Subject  string     `json:"subject"`
	Used     int64      `json:"used"`
	Limit    int64      `json:"limit"`
	Percent  float64    `json:"percent"`
	Period   string     `json:"period"`
	ResetsAt *time.Time `json:"resets_at,omitempty"`
	Exceeded bool       `json:"exceeded"`
}

// StatusTokenQuotas returns usage for each subject that has an effective quota.
// Subjects without a limit are omitted. Does not increment block counters.
func StatusTokenQuotas(ctx context.Context, q UsageQuerier, subjects Subjects, now time.Time) ([]QuotaStatus, error) {
	if q == nil {
		return nil, nil
	}
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return nil, fmt.Errorf("app settings: %w", err)
	}
	fallbackTZ := stringsOr(settings.TokenQuotaTimezone, "UTC")
	out := make([]QuotaStatus, 0, 3)

	if subjects.UserID != uuid.Nil {
		user, err := q.GetUserByID(ctx, subjects.UserID)
		if err != nil {
			return nil, fmt.Errorf("user: %w", err)
		}
		st, err := subjectStatus(ctx, SubjectUser, user.TokenQuota, settings.DefaultUserTokenQuota, fallbackTZ, now, func(since time.Time) (int64, error) {
			return q.SumUsageTokensForUserSince(ctx, db.SumUsageTokensForUserSinceParams{
				UserID:    subjects.UserID,
				CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
			})
		})
		if err != nil {
			return nil, err
		}
		if st != nil {
			out = append(out, *st)
		}
	}

	if subjects.AgentID.Valid {
		agent, err := q.GetAgentByID(ctx, subjects.AgentID.UUID)
		if err != nil {
			return nil, fmt.Errorf("agent: %w", err)
		}
		st, err := subjectStatus(ctx, SubjectAgent, agent.TokenQuota, settings.DefaultAgentTokenQuota, fallbackTZ, now, func(since time.Time) (int64, error) {
			return q.SumUsageTokensForAgentSince(ctx, db.SumUsageTokensForAgentSinceParams{
				AgentID:   uuid.NullUUID{UUID: subjects.AgentID.UUID, Valid: true},
				CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
			})
		})
		if err != nil {
			return nil, err
		}
		if st != nil {
			out = append(out, *st)
		}
	}

	if subjects.LLMID.Valid {
		llm, err := q.GetLLMByID(ctx, subjects.LLMID.UUID)
		if err != nil {
			return nil, fmt.Errorf("llm: %w", err)
		}
		st, err := subjectStatus(ctx, SubjectLLM, llm.TokenQuota, settings.DefaultLLMTokenQuota, fallbackTZ, now, func(since time.Time) (int64, error) {
			return q.SumUsageTokensForLLMSince(ctx, db.SumUsageTokensForLLMSinceParams{
				LLMID:     uuid.NullUUID{UUID: subjects.LLMID.UUID, Valid: true},
				CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
			})
		})
		if err != nil {
			return nil, err
		}
		if st != nil {
			out = append(out, *st)
		}
	}

	return out, nil
}

func subjectStatus(
	_ context.Context,
	subject string,
	entityRaw, defaultRaw []byte,
	fallbackTZ string,
	now time.Time,
	sumFn func(since time.Time) (int64, error),
) (*QuotaStatus, error) {
	spec, err := ResolveEffective(entityRaw, defaultRaw, fallbackTZ)
	if err != nil {
		return nil, err
	}
	if spec == nil {
		return nil, nil
	}
	since, resetsAt, err := WindowStart(spec, now)
	if err != nil {
		return nil, err
	}
	used, err := sumFn(since)
	if err != nil {
		return nil, fmt.Errorf("sum usage %s: %w", subject, err)
	}
	pct := 0.0
	if spec.LimitTokens > 0 {
		pct = (float64(used) / float64(spec.LimitTokens)) * 100
		pct = math.Round(pct*10) / 10
	}
	return &QuotaStatus{
		Subject:  subject,
		Used:     used,
		Limit:    spec.LimitTokens,
		Percent:  pct,
		Period:   spec.Period,
		ResetsAt: resetsAt,
		Exceeded: used >= spec.LimitTokens,
	}, nil
}
