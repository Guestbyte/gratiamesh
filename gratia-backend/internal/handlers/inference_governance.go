package handlers

import (
	"context"
	"net/http"

	"gratia/internal/db"
	"gratia/internal/guardrails"
	"gratia/internal/responses"

	"github.com/google/uuid"
)

func buildQuotaSubjects(target chatTarget) guardrails.Subjects {
	subjects := guardrails.Subjects{}
	switch target.kind {
	case chatTargetAgent:
		subjects.AgentID = uuid.NullUUID{UUID: target.agent.ID, Valid: true}
		subjects.LLMID = target.agent.LLMID
	case chatTargetLLM:
		subjects.LLMID = uuid.NullUUID{UUID: target.llm.ID, Valid: true}
	}
	return subjects
}

func runTokenQuotaPreCheck(w http.ResponseWriter, ctx context.Context, q *db.Queries, userID uuid.UUID, target chatTarget, body responses.RequestBody) bool {
	subjects := buildQuotaSubjects(target)
	subjects.UserID = userID
	reserved := responses.EstimateInputTokens(body, nil)
	return enforceTokenQuotas(w, ctx, q, subjects, reserved)
}
