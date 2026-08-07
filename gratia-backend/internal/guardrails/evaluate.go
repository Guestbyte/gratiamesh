package guardrails

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"gratia/internal/db"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

// UsageQuerier is the sqlc subset needed for quota sums.
type UsageQuerier interface {
	SumUsageTokensForUserSince(ctx context.Context, arg db.SumUsageTokensForUserSinceParams) (int64, error)
	SumUsageTokensForLLMSince(ctx context.Context, arg db.SumUsageTokensForLLMSinceParams) (int64, error)
	SumUsageTokensForAgentSince(ctx context.Context, arg db.SumUsageTokensForAgentSinceParams) (int64, error)
	GetAppSettings(ctx context.Context) (db.GratiaAppSetting, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (db.GratiaUser, error)
	GetAgentByID(ctx context.Context, id uuid.UUID) (db.GratiaAgent, error)
	GetLLMByID(ctx context.Context, id uuid.UUID) (db.GratiaLLM, error)
}

// Subjects carries optional IDs for a request.
type Subjects struct {
	UserID  uuid.UUID
	AgentID uuid.NullUUID
	LLMID   uuid.NullUUID
}

var blocksTotal atomic.Uint64
var blocksBySubject = struct {
	user  atomic.Uint64
	agent atomic.Uint64
	llm   atomic.Uint64
}{}

// IncBlock increments Prometheus-facing counters.
func IncBlock(subject string) {
	blocksTotal.Add(1)
	switch subject {
	case SubjectUser:
		blocksBySubject.user.Add(1)
	case SubjectAgent:
		blocksBySubject.agent.Add(1)
	case SubjectLLM:
		blocksBySubject.llm.Add(1)
	}
}

// BlockCounts returns counters for /metrics.
func BlockCounts() (total, user, agent, llm uint64) {
	return blocksTotal.Load(), blocksBySubject.user.Load(), blocksBySubject.agent.Load(), blocksBySubject.llm.Load()
}

// EvaluateTokenQuotas checks user, then agent, then llm (AND). First block wins.
func EvaluateTokenQuotas(ctx context.Context, q UsageQuerier, subjects Subjects, now time.Time) (Decision, error) {
	if q == nil {
		return Decision{Allow: true}, nil
	}
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return Decision{}, fmt.Errorf("app settings: %w", err)
	}
	fallbackTZ := stringsOr(settings.TokenQuotaTimezone, "UTC")

	if subjects.UserID != uuid.Nil {
		user, err := q.GetUserByID(ctx, subjects.UserID)
		if err != nil {
			return Decision{}, fmt.Errorf("user: %w", err)
		}
		d, err := checkSubject(ctx, q, SubjectUser, user.TokenQuota, settings.DefaultUserTokenQuota, fallbackTZ, now, func(since time.Time) (int64, error) {
			return q.SumUsageTokensForUserSince(ctx, db.SumUsageTokensForUserSinceParams{
				UserID:    subjects.UserID,
				CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
			})
		})
		if err != nil {
			return Decision{}, err
		}
		if !d.Allow {
			IncBlock(SubjectUser)
			return d, nil
		}
	}

	if subjects.AgentID.Valid {
		agent, err := q.GetAgentByID(ctx, subjects.AgentID.UUID)
		if err != nil {
			return Decision{}, fmt.Errorf("agent: %w", err)
		}
		d, err := checkSubject(ctx, q, SubjectAgent, agent.TokenQuota, settings.DefaultAgentTokenQuota, fallbackTZ, now, func(since time.Time) (int64, error) {
			return q.SumUsageTokensForAgentSince(ctx, db.SumUsageTokensForAgentSinceParams{
				AgentID:   uuid.NullUUID{UUID: subjects.AgentID.UUID, Valid: true},
				CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
			})
		})
		if err != nil {
			return Decision{}, err
		}
		if !d.Allow {
			IncBlock(SubjectAgent)
			return d, nil
		}
	}

	if subjects.LLMID.Valid {
		llm, err := q.GetLLMByID(ctx, subjects.LLMID.UUID)
		if err != nil {
			return Decision{}, fmt.Errorf("llm: %w", err)
		}
		d, err := checkSubject(ctx, q, SubjectLLM, llm.TokenQuota, settings.DefaultLLMTokenQuota, fallbackTZ, now, func(since time.Time) (int64, error) {
			return q.SumUsageTokensForLLMSince(ctx, db.SumUsageTokensForLLMSinceParams{
				LLMID:     uuid.NullUUID{UUID: subjects.LLMID.UUID, Valid: true},
				CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
			})
		})
		if err != nil {
			return Decision{}, err
		}
		if !d.Allow {
			IncBlock(SubjectLLM)
			return d, nil
		}
	}

	return Decision{Allow: true}, nil
}

func checkSubject(
	_ context.Context,
	_ UsageQuerier,
	subject string,
	entityRaw, defaultRaw []byte,
	fallbackTZ string,
	now time.Time,
	sumFn func(since time.Time) (int64, error),
) (Decision, error) {
	spec, err := ResolveEffective(entityRaw, defaultRaw, fallbackTZ)
	if err != nil {
		return Decision{}, err
	}
	if spec == nil {
		return Decision{Allow: true}, nil
	}
	since, _, err := WindowStart(spec, now)
	if err != nil {
		return Decision{}, err
	}
	used, err := sumFn(since)
	if err != nil {
		return Decision{}, fmt.Errorf("sum usage %s: %w", subject, err)
	}
	return Check(subject, spec, used, now)
}

func stringsOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
