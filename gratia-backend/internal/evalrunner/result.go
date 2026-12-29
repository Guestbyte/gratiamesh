package evalrunner

import (
	"context"

	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func finishCaseJudges(
	ctx context.Context,
	q *db.Queries,
	run db.GratiaEvalRun,
	row db.GratiaEvalDatasetRow,
	query, expectedAnswer, expectedBehavior, responseText string,
	trace *eval.ExecutionTrace,
	respJSON []byte,
	judges []eval.JudgeSpec,
	judgeModel *llmgateway.BifrostChatModel,
	thresholds eval.ThresholdsSpec,
	latency, tokens int,
	cost float64,
	out caseOutcome,
) caseOutcome {
	var toolsExecuted []string
	if trace != nil {
		toolsExecuted = make([]string, 0, len(trace.ToolsExecuted))
		for _, item := range trace.ToolsExecuted {
			toolsExecuted = append(toolsExecuted, item.Name)
		}
	}
	in := eval.JudgeCaseInput{
		Query:            query,
		ExpectedAnswer:   expectedAnswer,
		ExpectedBehavior: expectedBehavior,
		Response:         responseText,
		Trace:            trace,
		ToolsExecuted:    toolsExecuted,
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
	out.LatencyMs = latency
	out.JudgeScores = judgement.Scores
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
	prices eval.PriceTable,
) caseOutcome {
	return runOneCaseAgent(ctx, q, run, agent, judges, judgeModel, thresholds, row, prices)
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

// insertSkippedResult records a row skipped by the runner (missing query,
// target llm unavailable, etc.).
func insertSkippedResult(ctx context.Context, q *db.Queries, runID, rowID uuid.UUID, reason string) error {
	return persistResult(ctx, q, runID, rowID, nil, []byte("[]"), false, 0, 0, 0, reason)
}
