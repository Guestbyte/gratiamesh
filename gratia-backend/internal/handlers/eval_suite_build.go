package handlers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"

	"gratia/internal/alerts"
	"gratia/internal/db"
	"gratia/internal/eval"
	"gratia/internal/llmgateway"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

func requestToSuiteInput(req evalSuiteRequest) eval.SuiteInput {
	in := eval.SuiteInput{
		Name:                    req.Name,
		Description:             req.Description,
		DatasetID:               req.DatasetID,
		PinnedDatasetVersionID:  req.PinnedDatasetVersionID,
		UseLatestDatasetVersion: req.UseLatestDatasetVersion,
		TargetKind:              req.TargetKind,
		TargetAgentID:           req.TargetAgentID,
		TargetLLMID:             req.TargetLLMID,
		TargetOverrides:         req.TargetOverrides,
		JudgeLLMID:              req.JudgeLLMID,
		Judges:                  req.Judges,
		CompareBaseline:         req.CompareBaseline,
		ScheduleCron:            req.ScheduleCron,
		ScheduleEnabled:         req.ScheduleEnabled,
	}
	if req.Budgets != nil {
		in.Budgets = *req.Budgets
	} else {
		in.Budgets = eval.DefaultBudgets()
	}
	if req.Thresholds != nil {
		in.Thresholds = *req.Thresholds
	} else {
		in.Thresholds = eval.DefaultThresholds()
	}
	return in
}

func buildCreateSuiteParams(r *http.Request, q *db.Queries, userID uuid.UUID, req evalSuiteRequest) (db.CreateEvalSuiteParams, error) {
	in := requestToSuiteInput(req)
	if err := eval.NormalizeSuite(&in); err != nil {
		return db.CreateEvalSuiteParams{}, err
	}
	datasetID, pinnedID, agentID, llmID, judgeID, err := resolveSuiteRefs(r.Context(), q, in)
	if err != nil {
		return db.CreateEvalSuiteParams{}, err
	}
	judgesJSON, budgetsJSON, thresholdsJSON, overrides, err := marshalSuiteJSON(in)
	if err != nil {
		return db.CreateEvalSuiteParams{}, err
	}
	return db.CreateEvalSuiteParams{
		Name:                    in.Name,
		Description:             in.Description,
		DatasetID:               datasetID,
		PinnedDatasetVersionID:  pinnedID,
		UseLatestDatasetVersion: in.UseLatestDatasetVersion,
		TargetKind:              in.TargetKind,
		TargetAgentID:           agentID,
		TargetLLMID:             llmID,
		JudgeLLMID:              judgeID,
		CompareBaseline:         in.CompareBaseline,
		ScheduleCron:            scheduleCronText(in.ScheduleCron),
		ScheduleEnabled:         in.ScheduleEnabled,
		CreatedBy:               userID,
		TargetOverrides:         overrides,
		Judges:                  judgesJSON,
		Budgets:                 budgetsJSON,
		Thresholds:              thresholdsJSON,
		Notify:                  notifyFromRequestCreate(req.Notify),
	}, nil
}

func buildUpdateSuiteParams(r *http.Request, q *db.Queries, id uuid.UUID, req evalSuiteRequest) (db.UpdateEvalSuiteParams, error) {
	in := requestToSuiteInput(req)
	if err := eval.NormalizeSuite(&in); err != nil {
		return db.UpdateEvalSuiteParams{}, err
	}
	datasetID, pinnedID, agentID, llmID, judgeID, err := resolveSuiteRefs(r.Context(), q, in)
	if err != nil {
		return db.UpdateEvalSuiteParams{}, err
	}
	judgesJSON, budgetsJSON, thresholdsJSON, overrides, err := marshalSuiteJSON(in)
	if err != nil {
		return db.UpdateEvalSuiteParams{}, err
	}
	return db.UpdateEvalSuiteParams{
		ID:                      id,
		Name:                    in.Name,
		Description:             in.Description,
		DatasetID:               datasetID,
		PinnedDatasetVersionID:  pinnedID,
		UseLatestDatasetVersion: in.UseLatestDatasetVersion,
		TargetKind:              in.TargetKind,
		TargetAgentID:           agentID,
		TargetLLMID:             llmID,
		JudgeLLMID:              judgeID,
		CompareBaseline:         in.CompareBaseline,
		ScheduleCron:            scheduleCronText(in.ScheduleCron),
		ScheduleEnabled:         in.ScheduleEnabled,
		TargetOverrides:         overrides,
		Judges:                  judgesJSON,
		Budgets:                 budgetsJSON,
		Thresholds:              thresholdsJSON,
		Notify:                  notifyFromRequestUpdate(req.Notify),
	}, nil
}

func notifyFromRequestCreate(raw json.RawMessage) []byte {
	if len(raw) == 0 || string(raw) == "null" {
		b, _ := alerts.MarshalNotifySpec(alerts.DefaultNotifySpec())
		return b
	}
	return marshalNotifyRaw(raw)
}

func notifyFromRequestUpdate(raw json.RawMessage) []byte {
	if len(raw) == 0 || string(raw) == "null" {
		return nil // keep existing
	}
	return marshalNotifyRaw(raw)
}

func marshalNotifyRaw(raw json.RawMessage) []byte {
	spec := alerts.ParseNotifySpec(raw)
	b, err := alerts.MarshalNotifySpec(spec)
	if err != nil {
		b, _ = alerts.MarshalNotifySpec(alerts.DefaultNotifySpec())
	}
	return b
}

func marshalSuiteJSON(in eval.SuiteInput) (judges, budgets, thresholds, overrides []byte, err error) {
	judges, err = eval.MarshalJudges(in.Judges)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("judges: %w", err)
	}
	budgets, err = eval.MarshalBudgets(in.Budgets)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("budgets: %w", err)
	}
	thresholds, err = eval.MarshalThresholds(in.Thresholds)
	if err != nil {
		return nil, nil, nil, nil, fmt.Errorf("thresholds: %w", err)
	}
	overrides = in.TargetOverrides
	if len(overrides) == 0 {
		overrides = []byte(`{}`)
	}
	return judges, budgets, thresholds, overrides, nil
}

func resolveSuiteRefs(ctx context.Context, q *db.Queries, in eval.SuiteInput) (
	datasetID, pinnedID uuid.UUID,
	agentID, llmID, judgeID uuid.NullUUID,
	err error,
) {
	datasetID, err = uuid.Parse(in.DatasetID)
	if err != nil {
		return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("dataset_id invalid")
	}
	if _, err := q.GetEvalDatasetByID(ctx, datasetID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("dataset not found")
		}
		return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("dataset lookup failed")
	}
	pinnedID, err = uuid.Parse(in.PinnedDatasetVersionID)
	if err != nil {
		return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("pinned_dataset_version_id invalid")
	}
	ver, err := q.GetEvalDatasetVersionByID(ctx, pinnedID)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("pinned dataset version not found")
		}
		return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("version lookup failed")
	}
	if ver.DatasetID != datasetID {
		return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("pinned version does not belong to dataset")
	}

	switch in.TargetKind {
	case eval.TargetKindAgent:
		aid, perr := uuid.Parse(in.TargetAgentID)
		if perr != nil {
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("target_agent_id invalid")
		}
		if _, err := q.GetAgentByID(ctx, aid); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("target agent not found")
			}
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("agent lookup failed")
		}
		agentID = uuid.NullUUID{UUID: aid, Valid: true}
	case eval.TargetKindLLM:
		lid, perr := uuid.Parse(in.TargetLLMID)
		if perr != nil {
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("target_llm_id invalid")
		}
		if _, err := q.GetLLMByID(ctx, lid); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("target llm not found")
			}
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("llm lookup failed")
		}
		llmID = uuid.NullUUID{UUID: lid, Valid: true}
	}

	if in.JudgeLLMID != "" {
		jid, perr := uuid.Parse(in.JudgeLLMID)
		if perr != nil {
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("judge_llm_id invalid")
		}
		jrow, err := q.GetLLMByID(ctx, jid)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("judge llm not found")
			}
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("judge llm lookup failed")
		}
		if llmgateway.IsPoolLLM(jrow) {
			return uuid.Nil, uuid.Nil, agentID, llmID, judgeID, fmt.Errorf("judge llm cannot be a model pool")
		}
		judgeID = uuid.NullUUID{UUID: jid, Valid: true}
	}
	return datasetID, pinnedID, agentID, llmID, judgeID, nil
}

func resolveEffectiveDatasetVersion(ctx context.Context, q *db.Queries, suite db.GratiaEvalSuite) (uuid.UUID, error) {
	if !suite.UseLatestDatasetVersion {
		return suite.PinnedDatasetVersionID, nil
	}
	id, err := q.LatestEvalDatasetVersionID(ctx, suite.DatasetID)
	if err != nil {
		return suite.PinnedDatasetVersionID, err
	}
	return id, nil
}

func scheduleCronText(s string) pgtype.Text {
	s = strings.TrimSpace(s)
	if s == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: s, Valid: true}
}
