package handlers

import (
	"context"
	"errors"

	"gratia/internal/runtimeconfig"
)

func agentExecutionGateMessage(ctx context.Context) (string, bool) {
	if err := runtimeconfig.Check(ctx); err != nil {
		return agentExecutionErrorMessage(err)
	}
	return "", true
}

func agentExecutionErrorMessage(err error) (string, bool) {
	if errors.Is(err, runtimeconfig.ErrExecutionDisabled) {
		return "agent execution is disabled", false
	}
	if errors.Is(err, runtimeconfig.ErrRuntimeUnavailable) {
		return "runtime configuration unavailable", false
	}
	return "", true
}
