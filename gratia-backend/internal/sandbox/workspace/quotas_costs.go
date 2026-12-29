package workspace

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"gratia/internal/audit"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	ErrDailyQuotaExceeded      = errors.New("daily sandbox active minutes quota exceeded")
	ErrPersistentQuotaExceeded = errors.New("persistent sandbox storage quota exceeded")
)

// ResolveQuotaForRoles computes effective quota given global defaults and user RBAC role names.
// When multiple roles have overrides, the highest (most permissive) limit wins; 0 in an override means unlimited.
func ResolveQuotaForRoles(roleNames []string, gs GlobalSettings) RoleQuota {
	base := RoleQuota{
		DailyActiveMinutes: gs.DailyActiveMinutes,
		MaxPersistentBytes: gs.MaxPersistentBytesPerUser,
	}
	if len(gs.RoleQuotas) == 0 || len(roleNames) == 0 {
		return base
	}
	matched := false
	var best RoleQuota
	for _, rn := range roleNames {
		key := strings.ToLower(strings.TrimSpace(rn))
		var rq RoleQuota
		var ok bool
		if rq, ok = gs.RoleQuotas[key]; !ok {
			rq, ok = gs.RoleQuotas[rn]
		}
		if !ok {
			continue
		}
		if !matched {
			best = rq
			matched = true
			continue
		}
		if rq.DailyActiveMinutes == 0 || (best.DailyActiveMinutes > 0 && rq.DailyActiveMinutes > best.DailyActiveMinutes) {
			best.DailyActiveMinutes = rq.DailyActiveMinutes
		}
		if rq.MaxPersistentBytes == 0 || (best.MaxPersistentBytes > 0 && rq.MaxPersistentBytes > best.MaxPersistentBytes) {
			best.MaxPersistentBytes = rq.MaxPersistentBytes
		}
	}
	if !matched {
		return base
	}
	return best
}

// ResolveUserQuota looks up the user's RBAC roles and applies any matching RoleQuotas override.
func (m *Manager) ResolveUserQuota(ctx context.Context, userID uuid.UUID, gs GlobalSettings) RoleQuota {
	var names []string
	if m.Queries != nil && userID != uuid.Nil {
		if roles, err := m.Queries.ListUserRoles(ctx, userID); err == nil {
			for _, r := range roles {
				names = append(names, r.Name)
			}
		}
	}
	return ResolveQuotaForRoles(names, gs)
}

// UserDailyActiveSeconds returns seconds of sandbox activity used by userID since UTC midnight.
func (m *Manager) UserDailyActiveSeconds(ctx context.Context, userID uuid.UUID) (int64, error) {
	if m.Pool == nil || userID == uuid.Nil {
		return 0, nil
	}
	startOfDay := time.Now().UTC().Truncate(24 * time.Hour)
	var secs int64
	err := m.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(
			CASE
				WHEN status IN ('ready','running','creating','queued','closing')
					THEN GREATEST(0, EXTRACT(EPOCH FROM (now() - GREATEST(created_at, $2)))::bigint)
				ELSE active_seconds
			END
		), 0)::bigint
		FROM gratia.agent_sandbox_sessions
		WHERE user_id = $1 AND created_at >= $2
	`, userID, startOfDay).Scan(&secs)
	return secs, err
}

// CheckDailyActiveQuota returns an actionable error when userID has exhausted today's active-minute quota.
func (m *Manager) CheckDailyActiveQuota(ctx context.Context, userID uuid.UUID, gs GlobalSettings) error {
	q := m.ResolveUserQuota(ctx, userID, gs)
	if q.DailyActiveMinutes <= 0 {
		return nil
	}
	usedSecs, err := m.UserDailyActiveSeconds(ctx, userID)
	if err != nil {
		return nil
	}
	limitSecs := int64(q.DailyActiveMinutes) * 60
	if usedSecs >= limitSecs {
		metrics.IncAgentSandboxQuotaExceeded("daily_minutes")
		if m.Queries != nil {
			audit.Record(ctx, m.Queries, audit.Event{
				Action:       "agent_sandbox.quota_exceeded",
				ResourceType: "user",
				ResourceID:   userID.String(),
				Summary:      fmt.Sprintf("Daily sandbox active quota exceeded (%d/%d min)", usedSecs/60, q.DailyActiveMinutes),
				Detail:       map[string]any{"kind": "daily_minutes", "used_seconds": usedSecs, "limit_minutes": q.DailyActiveMinutes},
			})
		}
		return fmt.Errorf("%w: has agotado tu cuota diaria de sandbox (%d min/día). Vuelve mañana o solicita ampliación al administrador", ErrDailyQuotaExceeded, q.DailyActiveMinutes)
	}
	return nil
}

// CheckPersistentStorageQuota verifies that saving newBytes for (userID, agentID) stays within the user's persistent quota.
func (m *Manager) CheckPersistentStorageQuota(ctx context.Context, userID, excludeAgentID uuid.UUID, newBytes int64, gs GlobalSettings) error {
	q := m.ResolveUserQuota(ctx, userID, gs)
	if q.MaxPersistentBytes <= 0 || m.Pool == nil {
		return nil
	}
	var otherBytes int64
	_ = m.Pool.QueryRow(ctx, `
		SELECT COALESCE(SUM(size_bytes), 0)::bigint
		FROM gratia.agent_sandbox_snapshots
		WHERE user_id = $1 AND agent_id <> $2
	`, userID, excludeAgentID).Scan(&otherBytes)
	if otherBytes+newBytes > q.MaxPersistentBytes {
		metrics.IncAgentSandboxQuotaExceeded("persistent_bytes")
		if m.Queries != nil {
			audit.Record(ctx, m.Queries, audit.Event{
				Action:       "agent_sandbox.quota_exceeded",
				ResourceType: "user",
				ResourceID:   userID.String(),
				Summary:      fmt.Sprintf("Persistent sandbox storage quota exceeded (%d + %d > %d bytes)", otherBytes, newBytes, q.MaxPersistentBytes),
				Detail:       map[string]any{"kind": "persistent_bytes", "other_bytes": otherBytes, "new_bytes": newBytes, "limit_bytes": q.MaxPersistentBytes},
			})
		}
		return fmt.Errorf("%w: supera tu cuota de almacenamiento persistente (%d MB)", ErrPersistentQuotaExceeded, q.MaxPersistentBytes/(1024*1024))
	}
	return nil
}

// EstimateCost computes estimated sandbox cost from active compute seconds and storage bytes over a period of days.
func EstimateCost(activeSeconds, storageBytes int64, days int, p PricingConfig) float64 {
	if days <= 0 {
		days = 30
	}
	compute := (float64(activeSeconds) / 3600.0) * p.PerHour
	storageGB := float64(storageBytes) / (1024.0 * 1024.0 * 1024.0)
	storage := storageGB * (float64(days) / 30.0) * p.PerGBMonth
	return math.Round((compute+storage)*10000) / 10000
}

// UsageGroup holds aggregated sandbox usage and estimated cost for one dimension (total, user, or agent).
type UsageGroup struct {
	Key             string  `json:"key"`
	Label           string  `json:"label"`
	Sessions        int64   `json:"sessions"`
	ActiveSeconds   int64   `json:"active_seconds"`
	CPUSeconds      float64 `json:"cpu_seconds"`
	PeakMemoryBytes int64   `json:"peak_memory_bytes"`
	ArtifactBytes   int64   `json:"artifact_bytes"`
	SnapshotBytes   int64   `json:"snapshot_bytes"`
	EstimatedCost   float64 `json:"estimated_cost"`
}

// UsageSummary is the FinOps breakdown for agent sandboxes over a date range.
type UsageSummary struct {
	Currency string        `json:"currency"`
	Days     int           `json:"days"`
	Pricing  PricingConfig `json:"pricing"`
	Total    UsageGroup    `json:"total"`
	ByUser   []UsageGroup  `json:"by_user"`
	ByAgent  []UsageGroup  `json:"by_agent"`
}

// QueryUsageSummary aggregates sandbox resource usage and estimated cost over the last N days.
func QueryUsageSummary(ctx context.Context, pool *pgxpool.Pool, days int, gs GlobalSettings) (UsageSummary, error) {
	if days < 1 || days > 365 {
		days = 30
	}
	res := UsageSummary{
		Currency: gs.Pricing.Currency,
		Days:     days,
		Pricing:  gs.Pricing,
		ByUser:   []UsageGroup{},
		ByAgent:  []UsageGroup{},
	}
	if res.Currency == "" {
		res.Currency = "EUR"
	}
	if pool == nil {
		return res, nil
	}
	since := time.Now().UTC().Add(-time.Duration(days) * 24 * time.Hour)

	queryDim := func(keyExpr, labelExpr string) ([]UsageGroup, error) {
		groupBy := ""
		if keyExpr != "''" {
			groupBy = "GROUP BY 1, 2 ORDER BY 4 DESC, 3 DESC LIMIT 50"
		}
		q := fmt.Sprintf(`
			SELECT %s AS k, %s AS lbl,
				COUNT(*)::bigint,
				COALESCE(SUM(s.active_seconds), 0)::bigint,
				COALESCE(SUM(s.cpu_seconds), 0)::float8,
				COALESCE(MAX(s.peak_memory_bytes), 0)::bigint,
				COALESCE(SUM(s.artifact_bytes), 0)::bigint,
				COALESCE(SUM(s.snapshot_bytes), 0)::bigint
			FROM gratia.agent_sandbox_sessions s
			LEFT JOIN gratia.users u ON u.id = s.user_id
			LEFT JOIN gratia.agents a ON a.id = s.agent_id
			WHERE s.created_at >= $1
			%s
		`, keyExpr, labelExpr, groupBy)
		rows, err := pool.Query(ctx, q, since)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		var out []UsageGroup
		for rows.Next() {
			var g UsageGroup
			if err := rows.Scan(&g.Key, &g.Label, &g.Sessions, &g.ActiveSeconds, &g.CPUSeconds, &g.PeakMemoryBytes, &g.ArtifactBytes, &g.SnapshotBytes); err != nil {
				return nil, err
			}
			g.CPUSeconds = math.Round(g.CPUSeconds*100) / 100
			g.EstimatedCost = EstimateCost(g.ActiveSeconds, g.ArtifactBytes+g.SnapshotBytes, days, gs.Pricing)
			out = append(out, g)
		}
		return out, rows.Err()
	}

	if tot, err := queryDim("''", "''"); err == nil && len(tot) > 0 {
		res.Total = tot[0]
	} else if err != nil {
		return res, err
	}
	if byUser, err := queryDim("s.user_id::text", "COALESCE(NULLIF(TRIM(u.name), ''), u.email, s.user_id::text)"); err == nil {
		res.ByUser = byUser
	}
	if byAgent, err := queryDim("s.agent_id::text", "COALESCE(a.name, s.agent_id::text)"); err == nil {
		res.ByAgent = byAgent
	}
	return res, nil
}
