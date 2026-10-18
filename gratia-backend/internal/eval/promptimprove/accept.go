package promptimprove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"gratia/internal/agentversions"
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
	// CycleIndex if set picks cycles[i].proposed_prompt (0 = baseline).
	CycleIndex *int
	// CreatedBy records who promoted (optional).
	CreatedBy uuid.NullUUID
	// Force bypasses eval hard gate (records hard_gate_override in history).
	Force bool
}

// AcceptResult is returned after applying the prompt to the target.
type AcceptResult struct {
	Job              db.GratiaEvalPromptImproveJob
	HistoryID        string
	AppliedPrompt    string
	PreviousPrompt   string
	TargetKind       string
	AgentID          string
	SuiteID          string
	CycleIndex       *int
	HardGateOverride bool
	HardGateWarning  *eval.EvalWarning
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

	prompt, cycleIdx, err := resolveAcceptPrompt(job, opt)
	if err != nil {
		return out, err
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return out, fmt.Errorf("%w: empty prompt", ErrAcceptNotAllowed)
	}
	out.CycleIndex = cycleIdx

	suite, err := q.GetEvalSuiteByID(ctx, job.SuiteID)
	if err != nil {
		return out, fmt.Errorf("get suite: %w", err)
	}
	out.SuiteID = suite.ID.String()
	out.TargetKind = suite.TargetKind
	out.AppliedPrompt = prompt
	out.PreviousPrompt = job.BaselinePrompt

	if suite.TargetKind == eval.TargetKindAgent {
		runID := resolveAcceptRunID(job, cycleIdx)
		warn, werr := eval.HardGateAgainstRun(ctx, q, suite, runID)
		if werr != nil {
			return out, werr
		}
		if warn != nil {
			out.HardGateWarning = warn
			if !opt.Force {
				return out, fmt.Errorf("%w: %s (pass force=true to override)", eval.ErrHardGate, warn.Message)
			}
			out.HardGateOverride = true
		}
	}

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
		_, uerr := q.UpdateAgentSystemPrompt(ctx, db.UpdateAgentSystemPromptParams{
			ID:           agent.ID,
			SystemPrompt: pgtype.Text{String: prompt, Valid: true},
		})
		if uerr != nil {
			return out, fmt.Errorf("update agent system_prompt: %w", uerr)
		}
		// Prompt accept publishes: record a new agent version (entering-live)
		// so eval stamping and history reflect the promoted prompt.
		if verr := recordPromptImproveVersion(ctx, q, agent.ID, prompt, opt.CreatedBy); verr != nil {
			return out, fmt.Errorf("record agent version: %w", verr)
		}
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

	histParams := db.CreateEvalPromptAcceptHistoryParams{
		ImproveJobID:     uuid.NullUUID{UUID: job.ID, Valid: true},
		SuiteID:          suite.ID,
		TargetKind:       suite.TargetKind,
		PreviousPrompt:   out.PreviousPrompt,
		AcceptedPrompt:   prompt,
		BestPassRate:     job.BestPassRate,
		CreatedBy:        opt.CreatedBy,
		HardGateOverride: out.HardGateOverride,
	}
	if suite.TargetAgentID.Valid {
		histParams.AgentID = uuid.NullUUID{UUID: suite.TargetAgentID.UUID, Valid: true}
	}
	if cycleIdx != nil {
		histParams.CycleIndex = pgtype.Int4{Int32: int32(*cycleIdx), Valid: true}
	}
	if hist, herr := q.CreateEvalPromptAcceptHistory(ctx, histParams); herr == nil {
		out.HistoryID = hist.ID.String()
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
	if out.HistoryID != "" {
		report["accept_history_id"] = out.HistoryID
	}
	if cycleIdx != nil {
		report["accepted_cycle_index"] = *cycleIdx
	}
	report["hard_gate_override"] = out.HardGateOverride
	report["mutated_agent"] = suite.TargetKind == eval.TargetKindAgent
	reportBytes, _ := json.Marshal(report)

	finished, ferr := q.UpdateEvalPromptImproveFinished(ctx, db.UpdateEvalPromptImproveFinishedParams{
		ID:     job.ID,
		Status: job.Status, // keep completed/cancelled/failed
		Report: reportBytes,
	})
	if ferr != nil {
		return out, fmt.Errorf("prompt applied but report update failed: %w", ferr)
	}
	out.Job = finished
	return out, nil
}

func resolveAcceptRunID(job db.GratiaEvalPromptImproveJob, cycleIdx *int) uuid.UUID {
	if cycleIdx != nil {
		var cycles []CycleRecord
		_ = json.Unmarshal(job.Cycles, &cycles)
		for _, c := range cycles {
			if c.Index == *cycleIdx && strings.TrimSpace(c.EvalRunID) != "" {
				if id, err := uuid.Parse(c.EvalRunID); err == nil {
					return id
				}
			}
		}
	}
	if job.BestRunID.Valid {
		return job.BestRunID.UUID
	}
	return uuid.Nil
}

func resolveAcceptPrompt(job db.GratiaEvalPromptImproveJob, opt AcceptOptions) (string, *int, error) {
	if s := strings.TrimSpace(opt.Prompt); s != "" {
		return s, opt.CycleIndex, nil
	}
	if opt.CycleIndex != nil {
		var cycles []CycleRecord
		_ = json.Unmarshal(job.Cycles, &cycles)
		idx := *opt.CycleIndex
		for _, c := range cycles {
			if c.Index == idx {
				if strings.TrimSpace(c.ProposedPrompt) == "" {
					return "", nil, fmt.Errorf("%w: cycle %d has empty prompt", ErrAcceptNotAllowed, idx)
				}
				ci := idx
				return c.ProposedPrompt, &ci, nil
			}
		}
		return "", nil, fmt.Errorf("%w: cycle_index %d not found", ErrAcceptNotAllowed, idx)
	}
	return job.BestPrompt, nil, nil
}

// ResolveAcceptPrompt is exported for unit tests.
func ResolveAcceptPrompt(job db.GratiaEvalPromptImproveJob, opt AcceptOptions) (string, error) {
	p, _, err := resolveAcceptPrompt(job, opt)
	return p, err
}

// ResolveAcceptRunID is exported for unit tests.
func ResolveAcceptRunID(job db.GratiaEvalPromptImproveJob, cycleIdx *int) uuid.UUID {
	return resolveAcceptRunID(job, cycleIdx)
}

// recordPromptImproveVersion creates the next agent version (source
// prompt_improve) after a prompt accept mutated the live system_prompt.
// Best effort on missing history rows: versioning errors do not fail the
// accept (the prompt was already applied).
func recordPromptImproveVersion(ctx context.Context, q *db.Queries, agentID uuid.UUID, prompt string, createdBy uuid.NullUUID) error {
	agent, err := q.GetAgentByID(ctx, agentID)
	if err != nil {
		return err
	}
	next := agent.LiveVersionNumber + 1
	snap := agentversions.SnapshotFromAgent(agent)
	notes := "prompt-improve accept"
	if agent.SystemPrompt.Valid {
		notes = "prompt-improve accept (new system_prompt)"
	}
	if _, err := q.CreateAgentVersion(ctx, db.CreateAgentVersionParams{
		AgentID:        agentID,
		VersionNumber:  next,
		ConfigSnapshot: agentversions.Marshal(snap),
		Source:         agentversions.SourcePromptImprove,
		Notes:          pgtype.Text{String: notes, Valid: notes != ""},
		CreatedBy:      createdBy,
	}); err != nil {
		return err
	}
	_, err = q.SetAgentLiveVersionNumber(ctx, db.SetAgentLiveVersionNumberParams{
		ID:                agentID,
		LiveVersionNumber: next,
	})
	return err
}
