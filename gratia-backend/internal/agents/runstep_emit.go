package agents

import (
	"context"
	"strings"

	"gratia/internal/runstep"
)

func stepID(kind, callID, name string) string {
	callID = strings.TrimSpace(callID)
	if callID == "" {
		callID = strings.TrimSpace(name)
	}
	if callID == "" {
		callID = "step"
	}
	return kind + ":" + callID
}

func emitRunStep(ctx context.Context, kind, status, id, display, agentName, detail string) {
	runstep.Emit(ctx, runstep.Step{
		Kind:    kind,
		Status:  status,
		ID:      id,
		Display: runstep.Prettify(display),
		Tool:    strings.TrimSpace(display),
		Agent:   strings.TrimSpace(agentName),
		Detail:  detail,
	})
}
