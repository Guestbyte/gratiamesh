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
var blocksByKind = struct {
	tokenQuota   atomic.Uint64
	spendCap     atomic.Uint64
	maxRetries   atomic.Uint64
	citation     atomic.Uint64
	outputSchema atomic.Uint64
	doomLoop     atomic.Uint64
}{}

// IncBlock increments Prometheus-facing counters for token_quota subjects.
func IncBlock(subject string) {
	blocksTotal.Add(1)
	blocksByKind.tokenQuota.Add(1)
	switch subject {
	case SubjectUser:
		blocksBySubject.user.Add(1)
	case SubjectAgent:
		blocksBySubject.agent.Add(1)
	case SubjectLLM:
		blocksBySubject.llm.Add(1)
	}
}

// IncKindBlock increments counters for non-quota guardrail kinds (spend_cap, max_retries, citation).
func IncKindBlock(kind string) {
	blocksTotal.Add(1)
	switch kind {
	case KindSpendCap:
		blocksByKind.spendCap.Add(1)
	case KindMaxRetries:
		blocksByKind.maxRetries.Add(1)
	case KindRequireRAGCitation:
		blocksByKind.citation.Add(1)
	case KindOutputSchema:
		blocksByKind.outputSchema.Add(1)
	case KindTokenQuota:
		blocksByKind.tokenQuota.Add(1)
	}
}

// IncDoomLoopDetected increments the doom-loop detector counter (not a hard block).
func IncDoomLoopDetected() {
	doomLoopDetected.Add(1)
}

var doomLoopDetected atomic.Uint64

// DoomLoopDetectedCount returns total doom-loop detections for /metrics.
func DoomLoopDetectedCount() uint64 {
	return doomLoopDetected.Load()
}

// BlockCounts returns token_quota subject counters for /metrics.
func BlockCounts() (total, user, agent, llm uint64) {
	return blocksTotal.Load(), blocksBySubject.user.Load(), blocksBySubject.agent.Load(), blocksBySubject.llm.Load()
}

// KindBlockCounts returns per-kind block counters.
func KindBlockCounts() (tokenQuota, spendCap, maxRetries, citation, outputSchema uint64) {
	return blocksByKind.tokenQuota.Load(), blocksByKind.spendCap.Load(), blocksByKind.maxRetries.Load(), blocksByKind.citation.Load(), blocksByKind.outputSchema.Load()
}

// EvaluateTokenQuotas checks user, then agent, then llm (AND). First block wins.
// reserved is an estimated input-token count for the pending request (see EstimateInputTokens).
func EvaluateTokenQuotas(ctx context.Context, q UsageQuerier, subjects Subjects, now time.Time, reserved int64) (Decision, error) {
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
		d, err := checkSubject(ctx, q, SubjectUser, user.TokenQuota, settings.DefaultUserTokenQuota, fallbackTZ, now, reserved, func(since time.Time) (int64, error) {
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
		d, err := checkSubject(ctx, q, SubjectAgent, agent.TokenQuota, settings.DefaultAgentTokenQuota, fallbackTZ, now, reserved, func(since time.Time) (int64, error) {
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
		d, err := checkSubject(ctx, q, SubjectLLM, llm.TokenQuota, settings.DefaultLLMTokenQuota, fallbackTZ, now, reserved, func(since time.Time) (int64, error) {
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
	reserved int64,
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
	return Check(subject, spec, used, reserved, now)
}

func stringsOr(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
