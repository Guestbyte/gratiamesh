package evalrunner

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"golang.org/x/sync/errgroup"
)

// ErrPermanent marks non-retryable eval failures (empty dataset, bad suite, …).
var ErrPermanent = errors.New("permanent")

// USDPerToken is a rough FinOps estimate for budget caps (not billing).
const USDPerToken = 0.00001

// RunExecutor executes an eval run (agent cases + judges + summary).
type RunExecutor struct {
	Queries *db.Queries
	JobID   int64
}

// ExecuteRun processes a pending/running eval run end-to-end.
func (e *RunExecutor) ExecuteRun(ctx context.Context, runID uuid.UUID) error {
	if e == nil || e.Queries == nil {
		return fmt.Errorf("%w: nil executor", ErrPermanent)
	}
	q := e.Queries
	run, err := q.GetEvalRunByID(ctx, runID)
	if err != nil {
		return fmt.Errorf("%w: get eval run: %v", ErrPermanent, err)
	}
	if run.Status == "completed" || run.Status == "cancelled" {
		return nil
	}
	// Platform gm_* tools read auth.CurrentUserID; worker jobs have no JWT.
	// Impersonate the user who started the run (CreatedBy) for the whole execute.
	ctx = withEvalActor(ctx, run)

	suite, err := q.GetEvalSuiteByID(ctx, run.SuiteID)
	if err != nil {
		return finishFailed(ctx, q, runID, fmt.Errorf("get suite: %w", err))
	}

	// Eval stamping (plan §6): persist the agent version captured at run
	// creation so version lists can aggregate runs per version.
	if av, ok := eval.AgentVersionFromSnapshot(run.TargetSnapshot); ok {
		if _, err := q.SetEvalRunTargetAgentVersion(ctx, db.SetEvalRunTargetAgentVersionParams{
			ID:                 runID,
			TargetAgentVersion: pgtype.Int4{Int32: av, Valid: true},
		}); err != nil {
			log.Printf("[EvalRun] stamp target_agent_version: %v", err)
		}
	}

	jobID := pgtype.Int8{}
	if e.JobID > 0 {
		jobID = pgtype.Int8{Int64: e.JobID, Valid: true}
	}
	if _, err := q.UpdateEvalRunRunning(ctx, db.UpdateEvalRunRunningParams{
		ID: runID, JobID: jobID,
	}); err != nil {
		return fmt.Errorf("mark running: %w", err)
	}

	var judges []eval.JudgeSpec
	_ = json.Unmarshal(suite.Judges, &judges)
	if len(judges) == 0 {
		judges = eval.DefaultJudges()
	}
	var budgets eval.BudgetsSpec
	_ = json.Unmarshal(suite.Budgets, &budgets)
	budgets = eval.NormalizeBudgets(budgets)
	var thresholds eval.ThresholdsSpec
	_ = json.Unmarshal(suite.Thresholds, &thresholds)
	thresholds = eval.NormalizeThresholds(thresholds)

	var opCfg eval.OperationalConfig
	var prices eval.PriceTable
	if settings, serr := q.GetAppSettings(ctx); serr == nil {
		opCfg = eval.ParseOperationalConfig(settings.EvalOperationalConfig)
		prices = eval.ParsePriceTable(settings.ModelPrices)
	}
	budgets = eval.ApplyGlobalBudgets(budgets, opCfg)

	rows, err := q.ListEvalDatasetRowsAll(ctx, run.DatasetVersionID)
	if err != nil {
		return finishFailed(ctx, q, runID, fmt.Errorf("list rows: %w", err))
	}
	if len(rows) == 0 {
		return finishFailed(ctx, q, runID, fmt.Errorf("dataset version has no rows"))
	}

	judgeModel := eval.ResolveJudgeChatModel(ctx, q, suite.JudgeLLMID)
	needsLLMJudge := eval.NeedsLLMJudge(judges)
	if needsLLMJudge && judgeModel == nil {
		log.Printf("[EvalRun] run_id=%s judge LLM missing; llm judges will fail soft", runID)
	}

	var (
		agentTarget *db.GratiaAgent
		llmModel    *llmgateway.BifrostChatModel
		llmRow      db.GratiaLLM
		llmOverride eval.TargetOverridesSpec
	)
	switch suite.TargetKind {
	case eval.TargetKindAgent:
		if !suite.TargetAgentID.Valid {
			return finishFailed(ctx, q, runID, fmt.Errorf("suite missing target_agent_id"))
		}
		agent, aerr := q.GetAgentByID(ctx, suite.TargetAgentID.UUID)
		if aerr != nil {
			return finishFailed(ctx, q, runID, fmt.Errorf("get agent: %w", aerr))
		}
		if !agent.Enabled {
			return finishFailed(ctx, q, runID, fmt.Errorf("agent disabled"))
		}
		agent, aerr = eval.ApplyTargetOverrides(agent, suite.TargetOverrides)
		if aerr != nil {
			return finishFailed(ctx, q, runID, aerr)
		}
		if sp, ok := eval.SystemPromptFromSnapshot(run.TargetSnapshot); ok {
			agent.SystemPrompt = pgtype.Text{String: sp, Valid: true}
		}
		agentTarget = &agent
	case eval.TargetKindLLM:
		model, llm, ov, lerr := eval.ResolveTargetLLM(ctx, q, suite)
		if lerr != nil {
			return finishFailed(ctx, q, runID, lerr)
		}
		if sp, ok := eval.SystemPromptFromSnapshot(run.TargetSnapshot); ok {
			ov.SystemPrompt = &sp
		}
		llmModel = model
		llmRow = llm
		llmOverride = ov
	default:
		return finishFailed(ctx, q, runID, fmt.Errorf("target_kind=%s not supported", suite.TargetKind))
	}

	var (
		mu            sync.Mutex
		totalTokens   int64
		totalCost     float64
		passedCount   int64
		infraErrors   int64
		scoredCount   int64
		skippedCount  int64
		cancelReason  string
		judgeAcc      = eval.NewJudgeAccumulator()
		latencyAcc    eval.LatencyAccumulator
		pricedCases   int64
		unpricedCases int64
	)

	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(budgets.Concurrency)

	for _, row := range rows {
		row := row
		g.Go(func() error {
			select {
			case <-gctx.Done():
				return gctx.Err()
			default:
			}

			mu.Lock()
			cancelled := cancelReason != ""
			mu.Unlock()
			if !cancelled {
				if fresh, ferr := q.GetEvalRunByID(gctx, runID); ferr == nil && fresh.Status == "cancelled" {
					mu.Lock()
					if cancelReason == "" {
						cancelReason = "cancelled by user"
					}
					cancelled = true
					mu.Unlock()
				} else if ferr != nil && !errors.Is(ferr, context.Canceled) {
					// ignore transient lookup errors; keep running
				}
			}
			if cancelled {
				skipMsg := "skipped: cancelled"
				mu.Lock()
				reason := cancelReason
				mu.Unlock()
				if strings.HasPrefix(reason, "max_") {
					skipMsg = "skipped: budget exceeded"
				}
				_ = insertSkippedResult(ctx, q, runID, row.ID, skipMsg)
				mu.Lock()
				skippedCount++
				mu.Unlock()
				return nil
			}

			caseTimeout := time.Duration(budgets.TimeoutPerCaseSec) * time.Second
			cctx, cancel := context.WithTimeout(gctx, caseTimeout)
			defer cancel()

			var res caseOutcome
			if suite.TargetKind == eval.TargetKindLLM {
				res = runOneCaseLLM(cctx, q, run, llmModel, llmRow, llmOverride, judges, judgeModel, thresholds, row, prices)
			} else {
				res = runOneCaseAgent(cctx, q, run, *agentTarget, judges, judgeModel, thresholds, row, prices)
			}

			mu.Lock()
			defer mu.Unlock()
			totalTokens += int64(res.Tokens)
			totalCost += res.CostUSD
			if res.InfraError {
				infraErrors++
			} else {
				scoredCount++
				if res.Passed {
					passedCount++
				}
				judgeAcc.AddCaseScores(res.JudgeScores)
				latencyAcc.Add(res.LatencyMs)
				if res.CostFromPrices {
					pricedCases++
				} else if res.Tokens > 0 {
					unpricedCases++
				}
			}
			if budgets.MaxTokens != nil && totalTokens >= *budgets.MaxTokens {
				cancelReason = "max_tokens exceeded"
			}
			if budgets.MaxCostUSD > 0 && totalCost >= budgets.MaxCostUSD {
				cancelReason = "max_cost_usd exceeded"
			}
			if eval.EnforceGlobalRunCost(opCfg, totalCost) {
				cancelReason = "global_max_cost_usd exceeded"
			}
			return nil
		})
	}
	_ = g.Wait()

	finishCtx := context.WithoutCancel(ctx)
	status := "completed"
	errMsg := pgtype.Text{}
	if cancelReason != "" {
		status = "cancelled"
		errMsg = pgtype.Text{String: cancelReason, Valid: true}
	} else if errors.Is(ctx.Err(), context.Canceled) {
		status = "cancelled"
		errMsg = pgtype.Text{String: "cancelled: worker context done", Valid: true}
	}
	if latest, lerr := q.GetEvalRunByID(finishCtx, runID); lerr == nil && latest.Status == "cancelled" {
		status = "cancelled"
		if !errMsg.Valid && latest.ErrorMessage.Valid {
			errMsg = latest.ErrorMessage
		} else if !errMsg.Valid {
			errMsg = pgtype.Text{String: "cancelled by user", Valid: true}
		}
	}

	passRate := 0.0
	if scoredCount > 0 {
		passRate = float64(passedCount) / float64(scoredCount)
	}
	summary := map[string]any{
		"cases":          len(rows),
		"scored":         scoredCount,
		"passed":         passedCount,
		"infra_errors":   infraErrors,
		"skipped":        skippedCount,
		"pass_rate":      eval.Round3(passRate),
		"total_tokens":   totalTokens,
		"total_cost_usd": eval.Round3(totalCost),
	}
	if jm := judgeAcc.JudgesSummaryMap(); len(jm) > 0 {
		summary["judges"] = jm
	}
	for k, v := range latencyAcc.SummaryFields() {
		summary[k] = v
	}
	switch {
	case pricedCases > 0 && unpricedCases == 0:
		summary["cost_source"] = "model_prices"
	case pricedCases > 0:
		summary["cost_source"] = "mixed"
	default:
		summary["cost_source"] = "fallback_per_token"
	}
	summaryJSON, _ := json.Marshal(summary)

	var baselineID uuid.NullUUID
	var comparisonJSON []byte
	baseline, berr := q.FindBaselineEvalRun(finishCtx, db.FindBaselineEvalRunParams{
		SuiteID:          suite.ID,
		DatasetVersionID: run.DatasetVersionID,
		ID:               runID,
	})
	if berr == nil {
		baselineID = uuid.NullUUID{UUID: baseline.ID, Valid: true}
		comp := eval.CompareSummaries(baseline.Summary, summaryJSON, thresholds)
		if diff, derr := eval.DiffRuns(finishCtx, q, baseline.ID, runID, run.DatasetVersionID); derr == nil {
			eval.AttachCaseDiff(comp, diff)
		} else {
			log.Printf("[EvalRun] case diff lookup: %v", derr)
		}
		comparisonJSON, _ = json.Marshal(comp)
	} else if !errors.Is(berr, pgx.ErrNoRows) {
		log.Printf("[EvalRun] baseline lookup: %v", berr)
	}

	_, err = q.UpdateEvalRunFinished(finishCtx, db.UpdateEvalRunFinishedParams{
		ID:            runID,
		Status:        status,
		Summary:       summaryJSON,
		Comparison:    comparisonJSON,
		BaselineRunID: baselineID,
		TotalTokens:   int32(totalTokens),
		TotalCostUsd:  numericFromFloat(totalCost),
		ErrorMessage:  errMsg,
	})
	if err != nil {
		return fmt.Errorf("finish run: %w", err)
	}
	failedCases := scoredCount - passedCount
	if failedCases < 0 {
		failedCases = 0
	}
	metrics.RecordEvalRunFinished(status, passedCount, failedCases)
	log.Printf("[EvalRun] run_id=%s status=%s pass_rate=%.3f tokens=%d", runID, status, passRate, totalTokens)

	if status == "completed" {
		finished, ferr := q.GetEvalRunByID(finishCtx, runID)
		if ferr == nil {
			alerts.MaybeEvalRunAlert(finishCtx, q, suite, finished, finished.TriggeredBy)
		}
	} else if status == "failed" {
		errText := ""
		if errMsg.Valid {
			errText = errMsg.String
		}
		alerts.MaybeEvalRunFailed(finishCtx, q, runID, suite.ID, errText)
	}
	return nil
}
