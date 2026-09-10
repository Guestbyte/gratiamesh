package agentrun

import (
	"context"
	"testing"

	"gratia/internal/db"
)

func TestRun_ExternalAgent(t *testing.T) {
	res, err := Run(context.Background(), nil, db.GratiaAgent{
		AgentType: "external",
		Indicator: "ext-1",
	}, Options{})
	if err != ErrExternalAgent {
		t.Fatalf("expected ErrExternalAgent, got res=%+v err=%v", res, err)
	}
	if res.AgentIndicator != "ext-1" {
		t.Fatalf("expected indicator=ext-1, got %q", res.AgentIndicator)
	}
}
