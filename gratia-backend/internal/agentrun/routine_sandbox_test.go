package agentrun

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gratia/internal/db"
	"gratia/internal/sandbox/workspace"

	"github.com/google/uuid"
)

func TestApproveTool_RoutineSandboxPolicy(t *testing.T) {
	cfgBalanced, _ := json.Marshal(workspace.Config{
		Enabled:      true,
		ApprovalMode: workspace.ApprovalBalanced,
		Network:      workspace.NetworkConfig{Mode: workspace.NetworkModeInternet},
	})
	agent := db.GratiaAgent{ID: uuid.New(), Name: "routine-agent", SandboxConfig: cfgBalanced}
	// Ensure global internet is enabled in default manager settings? LoadSettings falls back to DefaultGlobalSettings (internet=false) when queries==nil,
	// so test with a command requiring approval in strict mode as well as blocked command.
	cfgStrict, _ := json.Marshal(workspace.Config{
		Enabled:      true,
		ApprovalMode: workspace.ApprovalStrict,
		Network:      workspace.NetworkConfig{Mode: workspace.NetworkModeNone},
	})
	strictAgent := db.GratiaAgent{ID: uuid.New(), Name: "strict-agent", SandboxConfig: cfgStrict}

	// 1. Blocked command (sudo) is STILL blocked in routines even when allow_sandbox_exec=true.
	fn := approveTool(nil, agent, uuid.New(), uuid.New())
	ctxAllow := workspace.WithRoutineExecution(context.Background(), true)
	err := fn(ctxAllow, workspace.ToolExec, "mutating", `{"command":"sudo id"}`, "tc-1")
	if err == nil || !strings.Contains(err.Error(), "blocked") {
		t.Fatalf("expected sudo to be blocked in routine, got: %v", err)
	}

	// 2. Strict agent command requiring approval cannot park for HITL in a routine.
	fnStrict := approveTool(nil, strictAgent, uuid.New(), uuid.New())
	err = fnStrict(ctxAllow, workspace.ToolExec, "mutating", `{"command":"python3 script.py"}`, "tc-2")
	if err == nil || !strings.Contains(err.Error(), "headless routines cannot park") {
		t.Fatalf("expected headless routine rejection for strict agent, got: %v", err)
	}

	// 3. Safe command in balanced mode passes in routine.
	err = fn(ctxAllow, workspace.ToolExec, "mutating", `{"command":"python3 script.py"}`, "tc-3")
	if err != nil {
		t.Fatalf("expected safe python command to pass in balanced routine, got: %v", err)
	}
}
