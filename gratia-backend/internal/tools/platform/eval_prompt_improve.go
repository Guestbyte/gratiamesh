package platform

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/auth"
	"gratia/internal/db"
	"gratia/internal/eval/promptimprove"
	"gratia/internal/jobqueue"
	"gratia/internal/rbac"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
)

func init() {
	register("eval.prompt_improve.start", actionStartPromptImprove)
	register("eval.prompt_improve.get", actionGetPromptImprove)
	register("eval.prompt_improve.list", actionListPromptImprove)
	register("eval.prompt_improve.cancel", actionCancelPromptImprove)
	register("eval.prompt_improve.accept", actionAcceptPromptImprove)
}

func actionStartPromptImprove(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalManage); err != nil {
		return "", err
	}
	var params struct {
		Confirm         bool   `json:"confirm"`
		ID              string `json:"id"`
		Name            string `json:"name"`
		MaxCycles       int    `json:"max_cycles"`
		ResearcherLLMID string `json:"researcher_llm_id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "eval.prompt_improve.start"); err != nil {
		return "", err
	}
	suite, err := resolveEvalSuite(ctx, queries, params.ID, params.Name)
	if err != nil {
		return "", err
	}
	baseline, err := promptimprove.BaselinePromptForSuite(ctx, queries, suite)
	if err != nil {
		return "", err
	}
	researcher := uuid.NullUUID{}
	if s := strings.TrimSpace(params.ResearcherLLMID); s != "" {
		lid, perr := uuid.Parse(s)
		if perr != nil {
			return "", fmt.Errorf("invalid researcher_llm_id")
		}
		researcher = uuid.NullUUID{UUID: lid, Valid: true}
	}
	createdBy := uuid.NullUUID{}
	if uid, uerr := auth.CurrentUserID(ctx); uerr == nil {
		if id, perr := uuid.Parse(uid); perr == nil {
			createdBy = uuid.NullUUID{UUID: id, Valid: true}
		}
	}
	job, err := queries.CreateEvalPromptImproveJob(ctx, db.CreateEvalPromptImproveJobParams{
		SuiteID:         suite.ID,
		MaxCycles:       int32(promptimprove.ClampMaxCycles(params.MaxCycles)),
		ResearcherLLMID: researcher,
		BaselinePrompt:  baseline,
		CreatedBy:       createdBy,
	})
	if err != nil {
		return "", err
	}
	bg, err := jobqueue.EnqueueReturning(ctx, queries, "PromptImproveJob", map[string]string{
		"improve_id": job.ID.String(),
	}, 2)
	if err != nil {
		return "", err
	}
	_, _ = queries.AttachEvalPromptImproveJobID(ctx, db.AttachEvalPromptImproveJobIDParams{
		ID:    job.ID,
		JobID: pgtype.Int8{Int64: bg.ID, Valid: true},
	})
	job, _ = queries.GetEvalPromptImproveJobByID(ctx, job.ID)
	return marshalPromptImprove(job)
}

func actionGetPromptImprove(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	job, err := queries.GetEvalPromptImproveJobByID(ctx, id)
	if err != nil {
		return "", err
	}
	return marshalPromptImprove(job)
}

func actionListPromptImprove(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalRead); err != nil {
		return "", err
	}
	var params struct {
		SuiteID string `json:"suite_id"`
		Status  string `json:"status"`
		Limit   int32  `json:"limit"`
	}
	_ = json.Unmarshal(emptyArgs(args), &params)
	if params.Limit <= 0 {
		params.Limit = 20
	}
	lp := db.ListEvalPromptImproveJobsParams{Limit: params.Limit, Offset: 0}
	if s := strings.TrimSpace(params.SuiteID); s != "" {
		id, err := uuid.Parse(s)
		if err != nil {
			return "", fmt.Errorf("invalid suite_id")
		}
		lp.SuiteID = uuid.NullUUID{UUID: id, Valid: true}
	}
	if s := strings.TrimSpace(params.Status); s != "" {
		lp.Status = pgtype.Text{String: s, Valid: true}
	}
	rows, err := queries.ListEvalPromptImproveJobs(ctx, lp)
	if err != nil {
		return "", err
	}
	items := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		items = append(items, promptImproveMap(row))
	}
	b, _ := json.Marshal(map[string]any{"items": items, "count": len(items)})
	return string(b), nil
}

func actionCancelPromptImprove(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalManage); err != nil {
		return "", err
	}
	var params struct {
		Confirm bool   `json:"confirm"`
		ID      string `json:"id"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "eval.prompt_improve.cancel"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	job, err := promptimprove.CancelImprove(ctx, queries, id)
	if err != nil {
		return "", err
	}
	return marshalPromptImprove(job)
}

func actionAcceptPromptImprove(ctx context.Context, queries *db.Queries, args json.RawMessage) (string, error) {
	if err := requirePerm(ctx, queries, rbac.PermEvalManage); err != nil {
		return "", err
	}
	var params struct {
		Confirm    bool   `json:"confirm"`
		ID         string `json:"id"`
		Prompt     string `json:"prompt"`
		CycleIndex *int   `json:"cycle_index"`
		Force      bool   `json:"force"`
	}
	if err := json.Unmarshal(emptyArgs(args), &params); err != nil {
		return "", err
	}
	if err := requireConfirm(params.Confirm, "eval.prompt_improve.accept"); err != nil {
		return "", err
	}
	id, err := uuid.Parse(strings.TrimSpace(params.ID))
	if err != nil {
		return "", fmt.Errorf("id required")
	}
	res, err := promptimprove.Accept(ctx, queries, id, promptimprove.AcceptOptions{
		Prompt:     params.Prompt,
		CycleIndex: params.CycleIndex,
		Force:      params.Force,
	})
	if err != nil {
		return "", err
	}
	out := promptImproveMap(res.Job)
	out["applied_prompt"] = res.AppliedPrompt
	out["previous_prompt"] = res.PreviousPrompt
	out["target_kind"] = res.TargetKind
	out["agent_id"] = res.AgentID
	out["accepted"] = true
	out["hard_gate_override"] = res.HardGateOverride
	b, err := json.Marshal(out)
	return string(b), err
}

func marshalPromptImprove(job db.GratiaEvalPromptImproveJob) (string, error) {
	b, err := json.Marshal(promptImproveMap(job))
	return string(b), err
}

func promptImproveMap(job db.GratiaEvalPromptImproveJob) map[string]any {
	m := map[string]any{
		"id":              job.ID.String(),
		"suite_id":        job.SuiteID.String(),
		"status":          job.Status,
		"max_cycles":      job.MaxCycles,
		"best_pass_rate":  job.BestPassRate,
		"mutates_agent":   false,
		"baseline_prompt": job.BaselinePrompt,
		"best_prompt":     job.BestPrompt,
	}
	if job.BestRunID.Valid {
		m["best_run_id"] = job.BestRunID.UUID.String()
	}
	if job.ResearcherLLMID.Valid {
		m["researcher_llm_id"] = job.ResearcherLLMID.UUID.String()
	}
	return m
}
