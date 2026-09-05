package promptimprove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/eval"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ErrAcceptNotAllowed is returned when the job cannot be accepted.
var ErrAcceptNotAllowed = errors.New("prompt improve accept not allowed")

// AcceptOptions selects which prompt to apply.
type AcceptOptions struct {
	// Prompt overrides best_prompt when non-empty.
	Prompt string
	// CycleIndex if >= 0 picks cycles[i].proposed_prompt (0 = baseline).
	CycleIndex *int
}

// AcceptResult is returned after applying the prompt to the target.
type AcceptResult struct {
	Job            db.GratiaEvalPromptImproveJob
	AppliedPrompt  string
	PreviousPrompt string
	TargetKind     string
	AgentID        string
	SuiteID        string
}

// Accept applies the chosen prompt to the suite target (agent system_prompt or
// LLM suite target_overrides). Requires an explicit operator action — never auto.
func Accept(ctx context.Context, q *db.Queries, improveID uuid.UUID, opt AcceptOptions) (AcceptResult, error) {
	var out AcceptResult
	if q == nil {
		return out, fmt.Errorf("%w: nil queries", ErrAcceptNotAllowed)
	}
	job, err := q.GetEvalPromptImproveJobByID(ctx, improveID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return out, fmt.Errorf("%w: job not found", ErrAcceptNotAllowed)
		}
		return out, err
	}
	if job.Status == "pending" || job.Status == "running" {
		return out, fmt.Errorf("%w: job still %s — wait until finished or cancel first", ErrAcceptNotAllowed, job.Status)
	}
	if job.Status == "failed" && strings.TrimSpace(job.BestPrompt) == "" {
		return out, fmt.Errorf("%w: failed job has no best_prompt", ErrAcceptNotAllowed)
	}

	prompt, err := resolveAcceptPrompt(job, opt)
	if err != nil {
		return out, err
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return out, fmt.Errorf("%w: empty prompt", ErrAcceptNotAllowed)
	}

	suite, err := q.GetEvalSuiteByID(ctx, job.SuiteID)
	if err != nil {
		return out, fmt.Errorf("get suite: %w", err)
	}
	out.SuiteID = suite.ID.String()
	out.TargetKind = suite.TargetKind
	out.AppliedPrompt = prompt
	out.PreviousPrompt = job.BaselinePrompt

	switch suite.TargetKind {
	case eval.TargetKindAgent:
		if !suite.TargetAgentID.Valid {
			return out, fmt.Errorf("%w: suite has no target_agent_id", ErrAcceptNotAllowed)
		}
		agent, aerr := q.GetAgentByID(ctx, suite.TargetAgentID.UUID)
		if aerr != nil {
			return out, fmt.Errorf("get agent: %w", aerr)
		}
		out.AgentID = agent.ID.String()
		if agent.SystemPrompt.Valid {
			out.PreviousPrompt = agent.SystemPrompt.String
		}
		updated, uerr := q.UpdateAgentSystemPrompt(ctx, db.UpdateAgentSystemPromptParams{
			ID:           agent.ID,
			SystemPrompt: pgtype.Text{String: prompt, Valid: true},
		})
		if uerr != nil {
			return out, fmt.Errorf("update agent system_prompt: %w", uerr)
		}
		_ = updated
	case eval.TargetKindLLM:
		ov := map[string]any{}
		if len(suite.TargetOverrides) > 0 {
			_ = json.Unmarshal(suite.TargetOverrides, &ov)
		}
		if prev, ok := ov["system_prompt"].(string); ok {
			out.PreviousPrompt = prev
		}
		ov["system_prompt"] = prompt
		raw, _ := json.Marshal(ov)
		_, uerr := q.UpdateEvalSuiteTargetOverrides(ctx, db.UpdateEvalSuiteTargetOverridesParams{
			ID:              suite.ID,
			TargetOverrides: raw,
		})
		if uerr != nil {
			return out, fmt.Errorf("update suite target_overrides: %w", uerr)
		}
	default:
		return out, fmt.Errorf("%w: unsupported target_kind %s", ErrAcceptNotAllowed, suite.TargetKind)
	}

	report := map[string]any{}
	if len(job.Report) > 0 {
		_ = json.Unmarshal(job.Report, &report)
	}
	report["accepted"] = true
	report["accepted_at"] = time.Now().UTC().Format(time.RFC3339)
	report["accepted_prompt"] = prompt
	report["previous_prompt"] = out.PreviousPrompt
	report["applied_target_kind"] = suite.TargetKind
	if out.AgentID != "" {
		report["applied_agent_id"] = out.AgentID
	}
	report["mutated_agent"] = suite.TargetKind == eval.TargetKindAgent
	reportBytes, _ := json.Marshal(report)

	finished, ferr := q.UpdateEvalPromptImproveFinished(ctx, db.UpdateEvalPromptImproveFinishedParams{
		ID:     job.ID,
		Status: job.Status, // keep completed/cancelled/failed
		Report: reportBytes,
	})
	if ferr != nil {
		// Target already updated; surface report update failure.
		return out, fmt.Errorf("prompt applied but report update failed: %w", ferr)
	}
	out.Job = finished
	return out, nil
}

func resolveAcceptPrompt(job db.GratiaEvalPromptImproveJob, opt AcceptOptions) (string, error) {
	if s := strings.TrimSpace(opt.Prompt); s != "" {
		return s, nil
	}
	if opt.CycleIndex != nil {
		var cycles []CycleRecord
		_ = json.Unmarshal(job.Cycles, &cycles)
		idx := *opt.CycleIndex
		for _, c := range cycles {
			if c.Index == idx {
				if strings.TrimSpace(c.ProposedPrompt) == "" {
					return "", fmt.Errorf("%w: cycle %d has empty prompt", ErrAcceptNotAllowed, idx)
				}
				return c.ProposedPrompt, nil
			}
		}
		return "", fmt.Errorf("%w: cycle_index %d not found", ErrAcceptNotAllowed, idx)
	}
	return job.BestPrompt, nil
}

// ResolveAcceptPrompt is exported for unit tests.
func ResolveAcceptPrompt(job db.GratiaEvalPromptImproveJob, opt AcceptOptions) (string, error) {
	return resolveAcceptPrompt(job, opt)
}
