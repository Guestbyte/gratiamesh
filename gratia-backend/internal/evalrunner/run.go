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

	"gratia/internal/agentrun"
	"gratia/internal/agents/memory"
	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/llmgateway"
	"gratia/internal/metrics"

	"github.com/cloudwego/eino/schema"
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

	suite, err := q.GetEvalSuiteByID(ctx, run.SuiteID)
	if err != nil {
		return finishFailed(ctx, q, runID, fmt.Errorf("get suite: %w", err))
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
		mu           sync.Mutex
		totalTokens  int64
		totalCost    float64
		passedCount  int64
		infraErrors  int64
		scoredCount  int64
		skippedCount int64
		cancelReason string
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
				res = runOneCaseLLM(cctx, q, run, llmModel, llmRow, llmOverride, judges, judgeModel, thresholds, row)
			} else {
				res = runOneCaseAgent(cctx, q, run, *agentTarget, judges, judgeModel, thresholds, row)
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
			}
			if budgets.MaxTokens != nil && totalTokens >= *budgets.MaxTokens {
				cancelReason = "max_tokens exceeded"
			}
			if budgets.MaxCostUSD > 0 && totalCost >= budgets.MaxCostUSD {
				cancelReason = "max_cost_usd exceeded"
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

type caseOutcome struct {
	Tokens     int
	CostUSD    float64
	Passed     bool
	InfraError bool
}

func runOneCaseAgent(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	agent db.GratiaAgent,
	judges []eval.JudgeSpec,
	judgeModel *llmgateway.BifrostChatModel,
	thresholds eval.ThresholdsSpec,
	row db.GratiaEvalDatasetRow,
) caseOutcome {
	start := time.Now()
	query := extractQuery(row.Input)
	expectedAnswer, expectedBehavior := extractExpected(row.Expected)
	out := caseOutcome{}

	if query == "" {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, 0, 0, 0, "empty query")
		out.InfraError = true
		return out
	}

	store := memory.NewSliceMessageStore([]*schema.Message{
		{Role: schema.User, Content: query},
	})
	ctx, usageAcc := llmgateway.WithUsageAccumulator(ctx)
	result, err := agentrun.Run(ctx, q, agent, agentrun.Options{
		SessionID: uuid.Nil,
		RunID:     uuid.New(),
		Store:     store,
	})
	latency := int(time.Since(start).Milliseconds())
	tokens := 0
	if usageAcc != nil {
		tokens = int(usageAcc.PromptTokens + usageAcc.CompletionTokens)
	}
	cost := float64(tokens) * USDPerToken
	out.Tokens = tokens
	out.CostUSD = cost

	if run.CreatedBy.Valid && tokens > 0 {
		recordEvalUsage(ctx, q, run, agent, usageAcc, latency)
	}

	if err != nil {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, latency, tokens, cost, err.Error())
		out.InfraError = true
		return out
	}

	responseText := ""
	if result.Message != nil {
		responseText = result.Message.Content
	}
	respJSON, _ := json.Marshal(map[string]any{
		"content": responseText,
		"agent":   agent.Name,
	})
	return finishCaseJudges(ctx, q, run, row, query, expectedAnswer, expectedBehavior, responseText, respJSON, judges, judgeModel, thresholds, latency, tokens, cost, out)
}

func runOneCaseLLM(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	model *llmgateway.BifrostChatModel,
	llm db.GratiaLLM,
	overrides eval.TargetOverridesSpec,
	judges []eval.JudgeSpec,
	judgeModel *llmgateway.BifrostChatModel,
	thresholds eval.ThresholdsSpec,
	row db.GratiaEvalDatasetRow,
) caseOutcome {
	start := time.Now()
	query := extractQuery(row.Input)
	expectedAnswer, expectedBehavior := extractExpected(row.Expected)
	out := caseOutcome{}

	if query == "" {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, 0, 0, 0, "empty query")
		out.InfraError = true
		return out
	}
	if model == nil {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, 0, 0, 0, "target llm unavailable")
		out.InfraError = true
		return out
	}

	msgs := make([]*schema.Message, 0, 2)
	if sys := eval.EffectiveSystemPrompt(overrides); sys != "" {
		msgs = append(msgs, &schema.Message{Role: schema.System, Content: sys})
	}
	msgs = append(msgs, &schema.Message{Role: schema.User, Content: query})

	ctx, usageAcc := llmgateway.WithUsageAccumulator(ctx)
	result, err := model.Generate(ctx, msgs)
	latency := int(time.Since(start).Milliseconds())
	tokens := 0
	if usageAcc != nil {
		tokens = int(usageAcc.PromptTokens + usageAcc.CompletionTokens)
	}
	cost := float64(tokens) * USDPerToken
	out.Tokens = tokens
	out.CostUSD = cost

	if run.CreatedBy.Valid && tokens > 0 {
		recordEvalUsageLLM(ctx, q, run, llm, usageAcc, latency)
	}

	if err != nil {
		_ = persistResult(ctx, q, run.ID, row.ID, nil, nil, false, latency, tokens, cost, err.Error())
		out.InfraError = true
		return out
	}

	responseText := ""
	if result != nil {
		responseText = result.Content
	}
	respJSON, _ := json.Marshal(map[string]any{
		"content": responseText,
		"llm":     llm.Name,
		"model":   llm.ModelName,
	})
	return finishCaseJudges(ctx, q, run, row, query, expectedAnswer, expectedBehavior, responseText, respJSON, judges, judgeModel, thresholds, latency, tokens, cost, out)
}

func finishCaseJudges(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	row db.GratiaEvalDatasetRow,
	query, expectedAnswer, expectedBehavior, responseText string,
	respJSON []byte,
	judges []eval.JudgeSpec,
	judgeModel *llmgateway.BifrostChatModel,
	thresholds eval.ThresholdsSpec,
	latency, tokens int,
	cost float64,
	out caseOutcome,
) caseOutcome {
	in := eval.JudgeCaseInput{
		Query:            query,
		ExpectedAnswer:   expectedAnswer,
		ExpectedBehavior: expectedBehavior,
		Response:         responseText,
		AdherenceMin:     thresholds.AdherenceMin,
	}
	scores := eval.RunDeterministicJudges(judges, in)
	for _, spec := range judges {
		if eval.IsLLMJudgeKind(spec.Kind) {
			scores = append(scores, eval.ScoreLLMJudge(ctx, judgeModel, spec, in))
		}
	}
	judgement := eval.AggregateCasePass(scores, thresholds.AdherenceMin)
	scoresJSON, _ := eval.MarshalJudgeScores(judgement.Scores)
	_ = persistResult(ctx, q, run.ID, row.ID, respJSON, scoresJSON, judgement.Passed, latency, tokens, cost, "")
	out.Passed = judgement.Passed
	return out
}

func runOneCase(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	agent db.GratiaAgent,
	judges []eval.JudgeSpec,
	judgeModel *llmgateway.BifrostChatModel,
	thresholds eval.ThresholdsSpec,
	row db.GratiaEvalDatasetRow,
) caseOutcome {
	return runOneCaseAgent(ctx, q, run, agent, judges, judgeModel, thresholds, row)
}

func persistResult(
	ctx context.Context,
	q *db.Queries,
	runID, rowID uuid.UUID,
	response, scores []byte,
	passed bool,
	latencyMs, tokens int,
	cost float64,
	errMsg string,
) error {
	params := db.CreateEvalRunResultParams{
		RunID:       runID,
		RowID:       rowID,
		Passed:      passed,
		Tokens:      int32(tokens),
		CostUsd:     numericFromFloat(cost),
		Response:    response,
		JudgeScores: scores,
	}
	if latencyMs > 0 {
		params.LatencyMs = pgtype.Int4{Int32: int32(latencyMs), Valid: true}
	}
	if errMsg != "" {
		params.Error = pgtype.Text{String: errMsg, Valid: true}
	}
	if len(params.JudgeScores) == 0 {
		params.JudgeScores = []byte("[]")
	}
	_, err := q.CreateEvalRunResult(ctx, params)
	return err
}

func insertSkippedResult(ctx context.Context, q *db.Queries, runID, rowID uuid.UUID, reason string) error {
	return persistResult(ctx, q, runID, rowID, nil, []byte("[]"), false, 0, 0, 0, reason)
}

func recordEvalUsage(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	agent db.GratiaAgent,
	acc *llmgateway.UsageAccumulator,
	latencyMs int,
) {
	if acc == nil || !run.CreatedBy.Valid {
		return
	}
	meta, _ := json.Marshal(map[string]any{
		"eval_run_id": run.ID.String(),
		"suite_id":    run.SuiteID.String(),
	})
	model := agent.Name
	llmID := uuid.NullUUID{}
	if agent.LLMID.Valid {
		llmID = agent.LLMID
		if llm, err := q.GetLLMByID(ctx, agent.LLMID.UUID); err == nil {
			model = llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)
		}
	}
	_, _ = q.InsertUsageLog(ctx, db.InsertUsageLogParams{
		UserID:     run.CreatedBy.UUID,
		LLMID:      llmID,
		ProviderID: uuid.NullUUID{},
		Model:      model,
		Operation:  "chat",
		TokensIn:   acc.PromptTokens,
		TokensOut:  acc.CompletionTokens,
		LatencyMs:  pgtype.Int4{Int32: int32(latencyMs), Valid: latencyMs > 0},
		Metadata:   meta,
		StatusCode: pgtype.Int4{Int32: 200, Valid: true},
		Source:     "eval",
		AgentID:    uuid.NullUUID{UUID: agent.ID, Valid: true},
	})
}

func recordEvalUsageLLM(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	llm db.GratiaLLM,
	acc *llmgateway.UsageAccumulator,
	latencyMs int,
) {
	if acc == nil || !run.CreatedBy.Valid {
		return
	}
	meta, _ := json.Marshal(map[string]any{
		"eval_run_id": run.ID.String(),
		"suite_id":    run.SuiteID.String(),
		"target":      "llm",
	})
	model := llmgateway.ModelLabel(llm.Provider, llm.ModelName, llm.Name)
	_, _ = q.InsertUsageLog(ctx, db.InsertUsageLogParams{
		UserID:     run.CreatedBy.UUID,
		LLMID:      uuid.NullUUID{UUID: llm.ID, Valid: true},
		ProviderID: uuid.NullUUID{},
		Model:      model,
		Operation:  "chat",
		TokensIn:   acc.PromptTokens,
		TokensOut:  acc.CompletionTokens,
		LatencyMs:  pgtype.Int4{Int32: int32(latencyMs), Valid: latencyMs > 0},
		Metadata:   meta,
		StatusCode: pgtype.Int4{Int32: 200, Valid: true},
		Source:     "eval",
		AgentID:    uuid.NullUUID{},
	})
}

func finishFailed(ctx context.Context, q *db.Queries, runID uuid.UUID, cause error) error {
	_, _ = q.UpdateEvalRunFinished(ctx, db.UpdateEvalRunFinishedParams{
		ID:           runID,
		Status:       "failed",
		TotalTokens:  0,
		TotalCostUsd: numericFromFloat(0),
		ErrorMessage: pgtype.Text{String: cause.Error(), Valid: true},
	})
	metrics.RecordEvalRunFinished("failed", 0, 0)
	suiteID := uuid.Nil
	if run, err := q.GetEvalRunByID(ctx, runID); err == nil {
		suiteID = run.SuiteID
	}
	alerts.MaybeEvalRunFailed(ctx, q, runID, suiteID, cause.Error())
	return fmt.Errorf("%w: %v", ErrPermanent, cause)
}

func extractQuery(inputJSON []byte) string {
	var m map[string]any
	if err := json.Unmarshal(inputJSON, &m); err != nil {
		return ""
	}
	if q, ok := m["query"].(string); ok {
		return q
	}
	return ""
}

func extractExpected(expectedJSON []byte) (answer, behavior string) {
	var m map[string]any
	if err := json.Unmarshal(expectedJSON, &m); err != nil {
		return "", ""
	}
	if a, ok := m["answer"].(string); ok {
		answer = a
	}
	if a, ok := m["expected_answer"].(string); ok && answer == "" {
		answer = a
	}
	if b, ok := m["expected_behavior"].(string); ok {
		behavior = b
	}
	return answer, behavior
}

func numericFromFloat(v float64) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%.6f", v))
	return n
}

