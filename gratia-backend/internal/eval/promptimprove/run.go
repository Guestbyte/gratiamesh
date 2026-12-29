package promptimprove

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/jobqueue"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ErrPermanent marks non-retryable improve failures.
var ErrPermanent = errors.New("permanent")

// RunExecutor orchestrates baseline + improve cycles.
type RunExecutor struct {
	Queries *db.Queries
	JobID   int64
	// EnqueueEval creates and enqueues an eval run; injectable for tests.
	EnqueueEval func(ctx context.Context, suite db.GratiaEvalSuite, prompt string) (uuid.UUID, error)
	// WaitEval blocks until terminal status; injectable for tests.
	WaitEval func(ctx context.Context, runID uuid.UUID) (db.GratiaEvalRun, error)
	// ResearchFn optional override for tests.
	ResearchFn func(ctx context.Context, in ResearchContext) (ResearchProposal, error)
}

// Execute runs the improve job end-to-end.
func (e *RunExecutor) Execute(ctx context.Context, improveID uuid.UUID) error {
	if e == nil || e.Queries == nil {
		return fmt.Errorf("%w: nil executor", ErrPermanent)
	}
	q := e.Queries
	job, err := q.GetEvalPromptImproveJobByID(ctx, improveID)
	if err != nil {
		return fmt.Errorf("%w: get improve job: %v", ErrPermanent, err)
	}
	if job.Status == "completed" || job.Status == "cancelled" {
		return nil
	}

	jobID := pgtype.Int8{}
	if e.JobID > 0 {
		jobID = pgtype.Int8{Int64: e.JobID, Valid: true}
	}
	if _, err := q.UpdateEvalPromptImproveRunning(ctx, db.UpdateEvalPromptImproveRunningParams{
		ID: improveID, JobID: jobID,
	}); err != nil {
		return fmt.Errorf("mark running: %w", err)
	}

	suite, err := q.GetEvalSuiteByID(ctx, job.SuiteID)
	if err != nil {
		return e.fail(ctx, improveID, fmt.Errorf("get suite: %w", err))
	}
	var thresholds eval.ThresholdsSpec
	_ = json.Unmarshal(suite.Thresholds, &thresholds)
	thresholds = eval.NormalizeThresholds(thresholds)

	baselinePrompt := job.BaselinePrompt
	if strings.TrimSpace(baselinePrompt) == "" {
		bp, berr := BaselinePromptForSuite(ctx, q, suite)
		if berr != nil {
			return e.fail(ctx, improveID, berr)
		}
		baselinePrompt = bp
	}

	enqueue := e.EnqueueEval
	if enqueue == nil {
		enqueue = func(ctx context.Context, suite db.GratiaEvalSuite, prompt string) (uuid.UUID, error) {
			return enqueueEvalWithPrompt(ctx, q, suite, prompt, job.CreatedBy)
		}
	}
	wait := e.WaitEval
	if wait == nil {
		wait = func(ctx context.Context, runID uuid.UUID) (db.GratiaEvalRun, error) {
			return WaitEvalRun(ctx, q, runID, 2*time.Second)
		}
	}
	researchFn := e.ResearchFn
	if researchFn == nil {
		model := ResolveResearcherModel(ctx, q, job.ResearcherLLMID, suite.JudgeLLMID)
		researchFn = func(ctx context.Context, in ResearchContext) (ResearchProposal, error) {
			return Research(ctx, model, in)
		}
	}

	cycles := []CycleRecord{}
	bestPrompt := baselinePrompt
	bestPass := 0.0
	var bestRunID uuid.NullUUID
	failedStrategies := []string{}
	lastRegression := false

	// Cycle 0: baseline measurement
	if cancelled, _ := e.isCancelled(ctx, improveID); cancelled {
		return nil
	}
	baseRunID, err := enqueue(ctx, suite, baselinePrompt)
	if err != nil {
		return e.fail(ctx, improveID, fmt.Errorf("baseline enqueue: %w", err))
	}
	baseRun, err := wait(ctx, baseRunID)
	if err != nil {
		return e.fail(ctx, improveID, fmt.Errorf("baseline wait: %w", err))
	}
	bestPass = passRateOf(baseRun.Summary)
	bestRunID = uuid.NullUUID{UUID: baseRun.ID, Valid: true}
	cycles = append(cycles, CycleRecord{
		Index: 0, Strategy: "baseline", ProposedPrompt: baselinePrompt,
		EvalRunID: baseRun.ID.String(), PassRate: bestPass, JudgeSummary: eval.JudgesFromSummary(baseRun.Summary),
		Accepted: true, Reason: "baseline measurement",
	})
	_ = e.saveProgress(ctx, improveID, baselinePrompt, bestPrompt, bestRunID, bestPass, cycles)

	agentCtx := e.buildAgentContext(ctx, suite)

	for i := 1; i <= int(job.MaxCycles); i++ {
		if cancelled, _ := e.isCancelled(ctx, improveID); cancelled {
			return nil
		}
		strategy := NextStrategy(failedStrategies, lastRegression)
		prop, rerr := researchFn(ctx, ResearchContext{
			StrategyHint:     strategy,
			BaselinePrompt:   baselinePrompt,
			CurrentBest:      bestPrompt,
			AgentName:        agentCtx.name,
			AgentDescription: agentCtx.desc,
			Tools:            agentCtx.tools,
			KnowledgeIDs:     agentCtx.knowledge,
			FailedCases:      e.failedCases(ctx, bestRunID),
			TriedStrategies:  failedStrategies,
		})
		if rerr != nil {
			return e.fail(ctx, improveID, rerr)
		}
		candidate := strings.TrimSpace(prop.ProposedSystemPrompt)
		if candidate == "" || candidate == bestPrompt {
			failedStrategies = append(failedStrategies, prop.Strategy)
			cycles = append(cycles, CycleRecord{
				Index: i, Strategy: prop.Strategy, Hypothesis: prop.Hypothesis,
				ProposedPrompt: candidate, Accepted: false, Reason: "empty or identical candidate",
				Risks: prop.Risks,
			})
			_ = e.saveProgress(ctx, improveID, candidate, bestPrompt, bestRunID, bestPass, cycles)
			lastRegression = false
			continue
		}

		runID, err := enqueue(ctx, suite, candidate)
		if err != nil {
			return e.fail(ctx, improveID, fmt.Errorf("cycle %d enqueue: %w", i, err))
		}
		run, err := wait(ctx, runID)
		if err != nil {
			return e.fail(ctx, improveID, fmt.Errorf("cycle %d wait: %w", i, err))
		}
		rate := passRateOf(run.Summary)
		var newlyFailed *eval.CaseDiffBucket
		newlyFailedCount := 0
		if bestRunID.Valid {
			if diff, derr := eval.DiffRuns(ctx, q, bestRunID.UUID, run.ID, run.DatasetVersionID); derr == nil {
				newlyFailedCount = diff.NewlyFailed.Total
				if newlyFailedCount > 0 {
					b := diff.NewlyFailed
					newlyFailed = &b
				}
			}
		}
		dec := DecideWithDiff(bestPass, rate, thresholds, newlyFailedCount)
		rec := CycleRecord{
			Index: i, Strategy: prop.Strategy, Hypothesis: prop.Hypothesis,
			ProposedPrompt: candidate, EvalRunID: run.ID.String(), PassRate: rate,
			JudgeSummary: eval.JudgesFromSummary(run.Summary),
			Accepted:     dec.Accepted, Regression: dec.Regression, Reason: dec.Reason, Risks: prop.Risks,
			NewlyFailed:  newlyFailed,
		}
		if dec.Accepted {
			bestPrompt = candidate
			bestPass = rate
			bestRunID = uuid.NullUUID{UUID: run.ID, Valid: true}
			lastRegression = false
		} else {
			failedStrategies = append(failedStrategies, prop.Strategy)
			lastRegression = dec.Regression
		}
		cycles = append(cycles, rec)
		_ = e.saveProgress(ctx, improveID, candidate, bestPrompt, bestRunID, bestPass, cycles)
		log.Printf("[PromptImprove] id=%s cycle=%d strategy=%s accepted=%v rate=%.3f", improveID, i, prop.Strategy, dec.Accepted, rate)
	}

	report, _ := json.Marshal(map[string]any{
		"baseline_prompt": baselinePrompt,
		"best_prompt":     bestPrompt,
		"best_pass_rate":  bestPass,
		"cycles":          len(cycles) - 1,
		"mutated_agent":   false,
		"note":            "best_prompt is advisory; agent was not modified",
	})
	params := db.UpdateEvalPromptImproveFinishedParams{
		ID:           improveID,
		Status:       "completed",
		BestPrompt:   pgtype.Text{String: bestPrompt, Valid: true},
		BestPassRate: pgtype.Float8{Float64: bestPass, Valid: true},
		Cycles:       MarshalCycles(cycles),
		Report:       report,
	}
	if bestRunID.Valid {
		params.BestRunID = bestRunID
	}
	_, err = q.UpdateEvalPromptImproveFinished(ctx, params)
	return err
}

func (e *RunExecutor) fail(ctx context.Context, id uuid.UUID, cause error) error {
	msg := cause.Error()
	_, _ = e.Queries.UpdateEvalPromptImproveFinished(context.WithoutCancel(ctx), db.UpdateEvalPromptImproveFinishedParams{
		ID:           id,
		Status:       "failed",
		ErrorMessage: pgtype.Text{String: msg, Valid: true},
	})
	return fmt.Errorf("%w: %v", ErrPermanent, cause)
}

func (e *RunExecutor) isCancelled(ctx context.Context, id uuid.UUID) (bool, error) {
	row, err := e.Queries.GetEvalPromptImproveJobByID(ctx, id)
	if err != nil {
		return false, err
	}
	return row.Status == "cancelled", nil
}

func (e *RunExecutor) saveProgress(ctx context.Context, id uuid.UUID, current, best string, bestRun uuid.NullUUID, rate float64, cycles []CycleRecord) error {
	_, err := e.Queries.UpdateEvalPromptImproveProgress(ctx, db.UpdateEvalPromptImproveProgressParams{
		ID:            id,
		CurrentPrompt: current,
		BestPrompt:    best,
		BestRunID:     bestRun,
		BestPassRate:  rate,
		Cycles:        MarshalCycles(cycles),
	})
	return err
}

type agentPack struct {
	name, desc string
	tools      []string
	knowledge  []string
}

func (e *RunExecutor) buildAgentContext(ctx context.Context, suite db.GratiaEvalSuite) agentPack {
	out := agentPack{}
	if suite.TargetKind != "agent" || !suite.TargetAgentID.Valid {
		return out
	}
	agent, err := e.Queries.GetAgentByID(ctx, suite.TargetAgentID.UUID)
	if err != nil {
		return out
	}
	out.name = agent.Name
	if agent.Description.Valid {
		out.desc = agent.Description.String
	}
	for _, kid := range agent.KnowledgeIds {
		out.knowledge = append(out.knowledge, kid.String())
	}
	tools, err := e.Queries.ListEffectiveToolsForAgent(ctx, agent.ID)
	if err == nil {
		for _, t := range tools {
			out.tools = append(out.tools, t.Name)
		}
	}
	return out
}

func (e *RunExecutor) failedCases(ctx context.Context, bestRun uuid.NullUUID) []FailedCase {
	if !bestRun.Valid {
		return nil
	}
	rows, err := e.Queries.ListEvalRunResults(ctx, db.ListEvalRunResultsParams{
		RunID: bestRun.UUID, Limit: eval.MaxRowsPerVersion, Offset: 0,
	})
	if err != nil {
		return nil
	}
	out := make([]FailedCase, 0, 8)
	for _, r := range rows {
		if r.Passed {
			continue
		}
		fc := FailedCase{
			JudgeReason: firstJudgeReason(r.JudgeScores),
			Response:    truncateRunes(extractResponseContent(r.Response), 1200),
			Trace:       summarizeResponseTrace(r.Response),
		}
		if row, err := e.Queries.GetEvalDatasetRowByID(ctx, r.RowID); err == nil {
			fc.Query = extractQuery(row.Input)
			fc.ExpectedBehavior = extractExpectedBehavior(row.Expected)
			fc.ExpectedAnswer = extractExpectedAnswer(row.Expected)
		}
		out = append(out, fc)
		if len(out) >= 8 {
			break
		}
	}
	return out
}

// summarizeResponseTrace builds a compact (~600 rune) summary of tools and cited docs
// from eval_run_results.response for the prompt-improve researcher.
func summarizeResponseTrace(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var resp struct {
		Trace *struct {
			ToolsExecuted []struct {
				Name  string `json:"name"`
				OK    bool   `json:"ok"`
				Error string `json:"error"`
			} `json:"tools_executed"`
		} `json:"trace"`
		Evidence *struct {
			Tools []struct {
				Name   string `json:"name"`
				Result string `json:"result"`
			} `json:"tools"`
			Citations []struct {
				FileName  string `json:"file_name"`
				SourceURI string `json:"source_uri"`
			} `json:"citations"`
		} `json:"evidence"`
	}
	if err := json.Unmarshal(raw, &resp); err != nil {
		return ""
	}
	var parts []string
	if resp.Trace != nil && len(resp.Trace.ToolsExecuted) > 0 {
		tp := make([]string, 0, len(resp.Trace.ToolsExecuted))
		for _, t := range resp.Trace.ToolsExecuted {
			st := "ok"
			if !t.OK {
				st = "err"
			}
			tp = append(tp, t.Name+"("+st+")")
		}
		parts = append(parts, "tools: "+strings.Join(tp, ", "))
	} else if resp.Evidence != nil && len(resp.Evidence.Tools) > 0 {
		tp := make([]string, 0, len(resp.Evidence.Tools))
		for _, t := range resp.Evidence.Tools {
			tp = append(tp, t.Name)
		}
		parts = append(parts, "tools: "+strings.Join(tp, ", "))
	}
	if resp.Evidence != nil && len(resp.Evidence.Citations) > 0 {
		seen := map[string]struct{}{}
		docs := make([]string, 0, len(resp.Evidence.Citations))
		for _, c := range resp.Evidence.Citations {
			name := strings.TrimSpace(c.FileName)
			if name == "" {
				name = strings.TrimSpace(c.SourceURI)
			}
			if name == "" {
				continue
			}
			if _, dup := seen[name]; dup {
				continue
			}
			seen[name] = struct{}{}
			docs = append(docs, name)
		}
		if len(docs) > 0 {
			parts = append(parts, "docs: "+strings.Join(docs, ", "))
		}
	}
	if len(parts) == 0 {
		return ""
	}
	return truncateRunes(strings.Join(parts, " | "), 600)
}

func firstJudgeReason(raw []byte) string {
	var scores []struct {
		Reason  string `json:"reason"`
		Primary bool   `json:"primary"`
	}
	if err := json.Unmarshal(raw, &scores); err != nil {
		var wrap struct {
			Scores []struct {
				Reason  string `json:"reason"`
				Primary bool   `json:"primary"`
			} `json:"scores"`
		}
		if json.Unmarshal(raw, &wrap) == nil {
			scores = wrap.Scores
		}
	}
	for _, s := range scores {
		if s.Primary && s.Reason != "" {
			return s.Reason
		}
	}
	if len(scores) > 0 {
		return scores[0].Reason
	}
	return ""
}

func extractQuery(input []byte) string {
	var m map[string]any
	if err := json.Unmarshal(input, &m); err != nil {
		return ""
	}
	for _, k := range []string{"query", "question", "prompt", "input"} {
		if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func extractExpectedBehavior(expected []byte) string {
	var m map[string]any
	if err := json.Unmarshal(expected, &m); err != nil {
		return ""
	}
	if v, ok := m["expected_behavior"].(string); ok {
		return strings.TrimSpace(v)
	}
	if v, ok := m["behavior"].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func extractExpectedAnswer(expected []byte) string {
	var m map[string]any
	if err := json.Unmarshal(expected, &m); err != nil {
		return ""
	}
	if v, ok := m["expected_answer"].(string); ok {
		return strings.TrimSpace(v)
	}
	if v, ok := m["answer"].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func extractResponseContent(raw []byte) string {
	if len(raw) == 0 {
		return ""
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return truncateRunes(strings.TrimSpace(string(raw)), 1200)
	}
	if v, ok := m["content"].(string); ok {
		return strings.TrimSpace(v)
	}
	if v, ok := m["response"].(string); ok {
		return strings.TrimSpace(v)
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func truncateRunes(s string, max int) string {
	if max <= 0 || s == "" {
		return s
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

func passRateOf(summary []byte) float64 {
	if len(summary) == 0 {
		return 0
	}
	var m map[string]any
	if err := json.Unmarshal(summary, &m); err != nil {
		return 0
	}
	switch v := m["pass_rate"].(type) {
	case float64:
		return v
	default:
		return 0
	}
}

// WaitEvalRun polls until terminal status or ctx done.
func WaitEvalRun(ctx context.Context, q *db.Queries, runID uuid.UUID, interval time.Duration) (db.GratiaEvalRun, error) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	for {
		run, err := q.GetEvalRunByID(ctx, runID)
		if err != nil {
			return run, err
		}
		switch run.Status {
		case "completed", "failed", "cancelled":
			return run, nil
		}
		select {
		case <-ctx.Done():
			return run, ctx.Err()
		case <-time.After(interval):
		}
	}
}

func enqueueEvalWithPrompt(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite, prompt string, createdBy uuid.NullUUID) (uuid.UUID, error) {
	versionID, err := resolveDatasetVersion(ctx, q, suite)
	if err != nil {
		return uuid.Nil, err
	}
	snapshot, err := buildSnapshotWithPrompt(ctx, q, suite, prompt)
	if err != nil {
		return uuid.Nil, err
	}
	run, err := q.CreateEvalRun(ctx, db.CreateEvalRunParams{
		SuiteID:          suite.ID,
		DatasetVersionID: versionID,
		TriggeredBy:      "prompt_improve",
		CreatedBy:        createdBy,
		TargetSnapshot:   snapshot,
	})
	if err != nil {
		return uuid.Nil, err
	}
	// Pass the map; jobqueue marshals args itself (a pre-marshaled []byte
	// would be re-encoded as a base64 string and the worker would reject it).
	job, err := jobqueue.EnqueueReturning(ctx, q, "EvalRunJob", map[string]string{
		"run_id": run.ID.String(),
	}, 3)
	if err != nil {
		_, _ = q.UpdateEvalRunFinished(ctx, db.UpdateEvalRunFinishedParams{
			ID: run.ID, Status: "failed",
			ErrorMessage: pgtype.Text{String: "enqueue failed: " + err.Error(), Valid: true},
		})
		return uuid.Nil, err
	}
	_, _ = q.AttachEvalRunJobID(ctx, db.AttachEvalRunJobIDParams{
		ID: run.ID, JobID: pgtype.Int8{Int64: job.ID, Valid: true},
	})
	return run.ID, nil
}

func resolveDatasetVersion(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite) (uuid.UUID, error) {
	if suite.UseLatestDatasetVersion {
		id, err := q.LatestEvalDatasetVersionID(ctx, suite.DatasetID)
		if err != nil {
			return suite.PinnedDatasetVersionID, err
		}
		return id, nil
	}
	return suite.PinnedDatasetVersionID, nil
}

func buildSnapshotWithPrompt(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite, prompt string) ([]byte, error) {
	switch suite.TargetKind {
	case eval.TargetKindAgent:
		if !suite.TargetAgentID.Valid {
			return nil, fmt.Errorf("missing target_agent_id")
		}
		agent, err := q.GetAgentByID(ctx, suite.TargetAgentID.UUID)
		if err != nil {
			return nil, err
		}
		agent, err = eval.ApplyTargetOverrides(agent, suite.TargetOverrides)
		if err != nil {
			return nil, err
		}
		agent.SystemPrompt = pgtype.Text{String: prompt, Valid: true}
		return eval.SnapshotWithSystemPrompt(eval.BuildTargetSnapshot(agent), prompt), nil
	case eval.TargetKindLLM:
		_, llm, ov, err := eval.ResolveTargetLLM(ctx, q, suite)
		if err != nil {
			return nil, err
		}
		ov.SystemPrompt = &prompt
		return eval.BuildLLMTargetSnapshot(llm, ov), nil
	default:
		return nil, fmt.Errorf("unsupported target_kind")
	}
}

// CancelImprove marks the job cancelled and best-effort cancels the background job.
func CancelImprove(ctx context.Context, q *db.Queries, id uuid.UUID) (db.GratiaEvalPromptImproveJob, error) {
	row, err := q.MarkEvalPromptImproveCancelled(ctx, db.MarkEvalPromptImproveCancelledParams{ID: id})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return row, fmt.Errorf("not cancellable")
		}
		return row, err
	}
	return row, nil
}
