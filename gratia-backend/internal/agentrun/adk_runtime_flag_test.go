package agentrun

import (
	"context"
	"os"
	"testing"

	"gratia/internal/agents/memory"
	"gratia/internal/db"

	"github.com/google/uuid"
)

func TestRunDispatch_Leaf_ADKDefaultOff(t *testing.T) {
	restore := ForceADKRuntimeForTest(false)
	defer restore()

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

func TestRunDispatch_Leaf_ADKEnabled_Path(t *testing.T) {
	restore := ForceADKRuntimeForTest(true)
	defer restore()

	devNull, _ := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if devNull != nil {
		origStderr := os.Stderr
		os.Stderr = devNull
		defer func() { os.Stderr = origStderr }()
	}

	_, err := Run(context.Background(), &db.Queries{}, db.GratiaAgent{
		AgentType:       "leaf",
		Indicator:       "leaf-x",
		Name:            "LeafX",
		ChatMemoryLimit: 5,
	}, Options{
		SessionID: uuid.New(),
		Store:     memory.NewSliceMessageStore(nil),
	})
	if err == nil {
		t.Fatal("expected error from leaf ADK path with nil queries (no DB pool)")
	}
	if err == ErrExternalAgent {
		t.Fatalf("leaf ADK should not short-circuit to external: err=%v", err)
	}
}
