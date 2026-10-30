// Package hitlgate pauses a tool call until an operator approves it, and
// refuses runs that would touch knowledge marked as containing PII.
package hitlgate

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/runstep"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	// WaitTimeout is how long a run blocks for an operator decision.
	WaitTimeout = 2 * time.Minute
	pollEvery   = 400 * time.Millisecond
)

// ErrRejected is returned when an operator rejects the tool call.
var ErrRejected = errors.New("hitl rejected")

// ErrExpired is returned when nobody decides before WaitTimeout.
var ErrExpired = errors.New("hitl expired")

// ErrPIIDenied is returned when pii_policy=deny and a linked collection is flagged.
var ErrPIIDenied = errors.New("agent pii_policy denies knowledge marked contains_pii")

// Store is the subset of db.Queries used while a run is paused.
type Store interface {
	InsertHITLRequest(ctx context.Context, arg db.InsertHITLRequestParams) (db.GratiaHitlRequest, error)
	GetHITLRequest(ctx context.Context, id uuid.UUID) (db.GratiaHitlRequest, error)
	GetKnowledgeByID(ctx context.Context, id uuid.UUID) (db.GratiaKnowledge, error)
}

// Enforce inserts a request and polls until approved, rejected, or expired.
// A nil store or a policy that does not require HITL returns nil immediately.
func Enforce(ctx context.Context, store Store, agent db.GratiaAgent, runID uuid.UUID, toolName, tier, args string) error {
	if store == nil {
		return nil
	}
	policy := guardrails.ParseToolHITL(agent.ToolHitl)
	if tier == "" {
		tier = guardrails.ClassifyTool(toolName, "")
	}
	if !guardrails.RequiresHITL(tier, policy) {
		return nil
	}
	hitlID := "hitl:" + toolName
	runstep.Emit(ctx, runstep.Step{
		Kind:    "hitl_pending",
		Status:  "running",
		ID:      hitlID,
		Tool:    toolName,
		Display: runstep.Prettify(toolName),
	})
	waitCtx, cancel := context.WithTimeout(ctx, WaitTimeout)
	defer cancel()

	var run uuid.NullUUID
	if runID != uuid.Nil {
		run = uuid.NullUUID{UUID: runID, Valid: true}
	}
	row, err := store.InsertHITLRequest(waitCtx, db.InsertHITLRequestParams{
		AgentID:     agent.ID,
		RunID:       run,
		ToolName:    toolName,
		RiskTier:    tier,
		ArgsPreview: preview(args, 240),
		ExpiresAt:   pgtype.Timestamptz{Time: time.Now().Add(WaitTimeout), Valid: true},
	})
	if err != nil {
		err = fmt.Errorf("hitl insert: %w", err)
		emitHITLResult(ctx, hitlID, toolName, err)
		return err
	}
	ticker := time.NewTicker(pollEvery)
	defer ticker.Stop()
	for {
		current, err := store.GetHITLRequest(waitCtx, row.ID)
		if err != nil {
			err = fmt.Errorf("hitl poll: %w", err)
			emitHITLResult(ctx, hitlID, toolName, err)
			return err
		}
		switch current.Status {
		case "approved":
			emitHITLResult(ctx, hitlID, toolName, nil)
			return nil
		case "rejected":
			err = fmt.Errorf("%w: tool %s", ErrRejected, toolName)
			emitHITLResult(ctx, hitlID, toolName, err)
			return err
		case "expired":
			err = fmt.Errorf("%w: tool %s", ErrExpired, toolName)
			emitHITLResult(ctx, hitlID, toolName, err)
			return err
		}
		if current.ExpiresAt.Valid && time.Now().After(current.ExpiresAt.Time) {
			err = fmt.Errorf("%w: tool %s", ErrExpired, toolName)
			emitHITLResult(ctx, hitlID, toolName, err)
			return err
		}
		select {
		case <-waitCtx.Done():
			if errors.Is(waitCtx.Err(), context.DeadlineExceeded) {
				err = fmt.Errorf("%w: tool %s", ErrExpired, toolName)
			} else {
				err = waitCtx.Err()
			}
			emitHITLResult(ctx, hitlID, toolName, err)
			return err
		case <-ticker.C:
		}
	}
}

func emitHITLResult(ctx context.Context, id, toolName string, err error) {
	kind, status := "hitl_approved", "done"
	detail := ""
	if err != nil {
		detail = err.Error()
		kind, status = "hitl_rejected", "error"
		if errors.Is(err, ErrExpired) {
			kind = "hitl_expired"
		}
	}
	runstep.Emit(ctx, runstep.Step{
		Kind:    kind,
		Status:  status,
		ID:      id,
		Tool:    toolName,
		Display: runstep.Prettify(toolName),
		Detail:  detail,
	})
}

// CheckPII refuses the run when the agent denies PII and a linked collection is flagged.
func CheckPII(ctx context.Context, store Store, agent db.GratiaAgent) error {
	if store == nil || guardrails.NormalizePIIPolicy(agent.PiiPolicy) != "deny" {
		return nil
	}
	for _, id := range agent.KnowledgeIds {
		row, err := store.GetKnowledgeByID(ctx, id)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				continue
			}
			return fmt.Errorf("pii check knowledge %s: %w", id, err)
		}
		if row.ContainsPii {
			return fmt.Errorf("%w: %s", ErrPIIDenied, row.Name)
		}
	}
	return nil
}

func preview(s string, max int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "…"
}
