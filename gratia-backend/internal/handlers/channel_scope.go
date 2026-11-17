package handlers

import (
	"context"
	"net/http"

	"gratia/internal/auth"
	"gratia/internal/httpx"

	"github.com/google/uuid"
)

// enforceChannelAgent rejects when a channel/embed token is scoped to another agent.
// Returns false if the response was already written.
func enforceChannelAgent(w http.ResponseWriter, ctx context.Context, agentID uuid.UUID) bool {
	forced, ok := auth.EmbedAgentID(ctx)
	if !ok {
		return true
	}
	if forced != agentID {
		httpx.WriteError(w, http.StatusForbidden, "channel key is scoped to a different agent")
		return false
	}
	return true
}

// enforceChannelAgentModel rejects LLM passthrough or wrong agent when scoped.
func enforceChannelAgentModel(w http.ResponseWriter, ctx context.Context, target chatTarget) bool {
	forced, ok := auth.EmbedAgentID(ctx)
	if !ok {
		return true
	}
	if target.kind != chatTargetAgent || target.agent.ID != forced {
		httpx.WriteError(w, http.StatusForbidden, "channel key is scoped to a different agent")
		return false
	}
	return true
}
