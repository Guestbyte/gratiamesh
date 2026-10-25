package alerts

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"gratia/internal/db"
	"gratia/internal/guardrails"
)

// MaybeQuotaWarning fires FinOps soft-warn (2a) when usage crosses warn % but is still under limit.
func MaybeQuotaWarning(ctx context.Context, q *db.Queries, subjects guardrails.Subjects, now time.Time, reserved int64) {
	if q == nil {
		return
	}
	settings, err := q.GetAppSettings(ctx)
	if err != nil {
		return
	}
	warnPct := ClampWarnPercent(settings.TokenQuotaWarnPercent)
	rcpt := ParseRecipients(settings.AlertDefaultRecipients)
	fallbackTZ := settings.TokenQuotaTimezone
	if fallbackTZ == "" {
		fallbackTZ = "UTC"
	}

	check := func(subject string, entityRaw, defaultRaw []byte, resourceType, resourceID string, sumFn func(since time.Time) (int64, error)) {
		spec, err := guardrails.ResolveEffective(entityRaw, defaultRaw, fallbackTZ)
		if err != nil || spec == nil || spec.LimitTokens <= 0 {
			return
		}
		since, _, err := guardrails.WindowStart(spec, now)
		if err != nil {
			return
		}
		used, err := sumFn(since)
		if err != nil {
			return
		}
		if !ShouldWarnQuota(used, reserved, spec.LimitTokens, warnPct) {
			return
		}
		msg := FormatQuotaWarnMessage(subject, used, reserved, spec.LimitTokens, warnPct, string(spec.Period))
		link := PublicBaseURL() + "/admin/manage/settings"
		// Dedupe per subject + UTC hour so repeated requests don't spam.
		hour := now.UTC().Format("2006010215")
		dedupe := fmt.Sprintf("%s:%s:%s", KindQuotaWarning, subject, hour)
		projected := used + reserved
		Service{Q: q}.Fire(ctx, FireInput{
			Kind:         KindQuotaWarning,
			Severity:     SeverityWarning,
			ResourceType: resourceType,
			ResourceID:   resourceID,
			DedupeKey:    dedupe,
			Recipients:   rcpt,
			Payload: map[string]any{
				"subject":      subject,
				"used":         used,
				"reserved":     reserved,
				"projected":    projected,
				"limit":        spec.LimitTokens,
				"warn_percent": warnPct,
				"period":       spec.Period,
				"message":      msg,
			},
			Subject: "[GratiaMesh] Token quota soft-warn: " + subject,
			Body:    msg + "\n\nSettings: " + link + "\n",
		})
	}

	if subjects.UserID != uuid.Nil {
		user, err := q.GetUserByID(ctx, subjects.UserID)
		if err == nil {
			check(guardrails.SubjectUser, user.TokenQuota, settings.DefaultUserTokenQuota, "user", subjects.UserID.String(), func(since time.Time) (int64, error) {
				return q.SumUsageTokensForUserSince(ctx, db.SumUsageTokensForUserSinceParams{
					UserID:    subjects.UserID,
					CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
				})
			})
		}
	}
	if subjects.AgentID.Valid {
		agent, err := q.GetAgentByID(ctx, subjects.AgentID.UUID)
		if err == nil {
			check(guardrails.SubjectAgent, agent.TokenQuota, settings.DefaultAgentTokenQuota, "agent", subjects.AgentID.UUID.String(), func(since time.Time) (int64, error) {
				return q.SumUsageTokensForAgentSince(ctx, db.SumUsageTokensForAgentSinceParams{
					AgentID:   uuid.NullUUID{UUID: subjects.AgentID.UUID, Valid: true},
					CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
				})
			})
		}
	}
	if subjects.LLMID.Valid {
		llm, err := q.GetLLMByID(ctx, subjects.LLMID.UUID)
		if err == nil {
			check(guardrails.SubjectLLM, llm.TokenQuota, settings.DefaultLLMTokenQuota, "llm", subjects.LLMID.UUID.String(), func(since time.Time) (int64, error) {
				return q.SumUsageTokensForLLMSince(ctx, db.SumUsageTokensForLLMSinceParams{
					LLMID:     uuid.NullUUID{UUID: subjects.LLMID.UUID, Valid: true},
					CreatedAt: pgtype.Timestamptz{Time: since, Valid: true},
				})
			})
		}
	}
}
