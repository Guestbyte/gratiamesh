package jobs

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"runtime/debug"
	"time"

	"gratia/internal/agentrun"
	"gratia/internal/db"
	"gratia/internal/jobcontrol"
	"gratia/internal/knowledgesvc"
	"gratia/internal/observability"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const agentRoutinesAdvisoryLockKey int64 = 88420142

// AgentRoutine represents a scheduled recurring prompt run for an agent (with optional sandbox support).
type AgentRoutine struct {
	ID               uuid.UUID     `json:"id"`
	Name             string        `json:"name"`
	AgentID          uuid.UUID     `json:"agent_id"`
	OwnerUserID      uuid.UUID     `json:"owner_user_id"`
	Prompt           string        `json:"prompt"`
	SchedulePreset   string        `json:"schedule_preset"`
	Enabled          bool          `json:"enabled"`
	AllowSandboxExec bool          `json:"allow_sandbox_exec"`
	LastRunID        uuid.NullUUID `json:"last_run_id,omitempty"`
	LastRunAt        *time.Time    `json:"last_run_at,omitempty"`
	NextRunAt        *time.Time    `json:"next_run_at,omitempty"`
	CreatedAt        time.Time     `json:"created_at"`
	UpdatedAt        time.Time     `json:"updated_at"`
}

// ScheduleAgentRoutinesEvery ticks due agent routines and enqueues AgentRunJob runs.
func ScheduleAgentRoutinesEvery(ctx context.Context, q *db.Queries, interval time.Duration) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("[ScheduleAgentRoutinesEvery] panic recovered: %v\n%s", r, debug.Stack())
			}
		}()
		t := time.NewTicker(interval)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				_ = observability.RunScheduledTask(ctx, "agent_routines", func(ctx context.Context) error {
					tickAgentRoutines(ctx, db.Pool, q)
					return nil
				})
			}
		}
	}()
}

func tickAgentRoutines(ctx context.Context, pool *pgxpool.Pool, q *db.Queries) {
	if pool == nil || q == nil {
		return
	}
	paused, err := jobcontrol.IsKindPaused(ctx, q, KindAgentRun)
	if err != nil || paused {
		return
	}
	var locked bool
	if err := pool.QueryRow(ctx, `SELECT pg_try_advisory_lock($1)`, agentRoutinesAdvisoryLockKey).Scan(&locked); err != nil || !locked {
		return
	}
	defer func() {
		_, _ = pool.Exec(context.Background(), `SELECT pg_advisory_unlock($1)`, agentRoutinesAdvisoryLockKey)
	}()

	rows, err := pool.Query(ctx, `SELECT id, name, agent_id, owner_user_id, prompt, schedule_preset, enabled, allow_sandbox_exec FROM gratia.agent_routines WHERE enabled = true AND next_run_at IS NOT NULL AND next_run_at <= now() ORDER BY next_run_at ASC LIMIT 16`)
	if err != nil {
		log.Printf("[ScheduleAgentRoutinesEvery] list due: %v", err)
		return
	}
	var due []AgentRoutine
	for rows.Next() {
		var r AgentRoutine
		if err := rows.Scan(&r.ID, &r.Name, &r.AgentID, &r.OwnerUserID, &r.Prompt, &r.SchedulePreset, &r.Enabled, &r.AllowSandboxExec); err == nil {
			due = append(due, r)
		}
	}
	rows.Close()

	for _, r := range due {
		if _, err := EnqueueAgentRoutineRun(ctx, pool, q, r); err != nil {
			log.Printf("[ScheduleAgentRoutinesEvery] routine %s (%s): %v", r.ID, r.Name, err)
			// Advance next_run_at even on error so a broken routine does not spin every minute.
			next := knowledgesvc.ComputeNextSyncAt(r.SchedulePreset)
			_, _ = pool.Exec(ctx, `UPDATE gratia.agent_routines SET next_run_at = $2, updated_at = now() WHERE id = $1`, r.ID, next)
		}
	}
}

// EnqueueAgentRoutineRun creates a dedicated chat session for the routine and enqueues an AgentRunJob.
func EnqueueAgentRoutineRun(ctx context.Context, pool *pgxpool.Pool, q *db.Queries, r AgentRoutine) (uuid.UUID, error) {
	meta, _ := json.Marshal(map[string]any{
		"trigger":            "routine",
		"routine_id":         r.ID.String(),
		"allow_sandbox_exec": r.AllowSandboxExec,
	})
	chatSess, err := q.CreateChatSession(ctx, db.CreateChatSessionParams{
		UserID:   r.OwnerUserID,
		AgentID:  uuid.NullUUID{UUID: r.AgentID, Valid: true},
		Title:    pgtype.Text{String: "[Routine] " + r.Name, Valid: true},
		Metadata: meta,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("create routine chat session: %w", err)
	}
	runID, err := agentrun.ScheduleAsyncRunInput(ctx, q, r.AgentID, r.OwnerUserID, agentrun.AsyncRunInput{
		SessionID:        chatSess.ID,
		Message:          r.Prompt,
		TriggerKind:      "routine",
		RoutineID:        r.ID.String(),
		AllowSandboxExec: r.AllowSandboxExec,
	})
	if err != nil {
		return uuid.Nil, err
	}
	next := knowledgesvc.ComputeNextSyncAt(r.SchedulePreset)
	if pool != nil {
		_, _ = pool.Exec(ctx,
			`UPDATE gratia.agent_routines SET last_run_id = $2, last_run_at = now(), next_run_at = $3, updated_at = now() WHERE id = $1`,
			r.ID, runID, next,
		)
	}
	return runID, nil
}
