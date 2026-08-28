package platform

import (
	"testing"
	"time"

	"gratia/internal/sandbox/operator"
)

func TestValidatePlatformSandboxSourceCodePython(t *testing.T) {
	policy := operator.ScriptPolicyOpen
	src := "def execute(input):\n    return {'ok': True}\n"
	if err := validatePlatformSandboxSourceCode(src, "python", policy); err != nil {
		t.Fatalf("valid python: %v", err)
	}
}

func TestValidatePlatformSandboxSourceCodeMissingExecute(t *testing.T) {
	err := validatePlatformSandboxSourceCode("print('hi')", "python", operator.ScriptPolicyOpen)
	if err == nil {
		t.Fatal("expected error for missing execute")
	}
}

func TestValidatePlatformSandboxSourceCodeTooLarge(t *testing.T) {
	src := "def execute(input):\n" + string(make([]byte, maxSandboxCommandSourceBytes))
	err := validatePlatformSandboxSourceCode(src, "python", operator.ScriptPolicyOpen)
	if err == nil {
		t.Fatal("expected size limit error")
	}
}

func TestNormalizePlatformExecutionTimeoutSec(t *testing.T) {
	if got := normalizePlatformExecutionTimeoutSec(0); got != 60 {
		t.Fatalf("default=%d", got)
	}
	if got := normalizePlatformExecutionTimeoutSec(45); got != 45 {
		t.Fatalf("45=%d", got)
	}
	if got := normalizePlatformExecutionTimeoutSec(999); got != 120 {
		t.Fatalf("max=%d", got)
	}
}

func TestAppendPlatformCommandSourceVersion(t *testing.T) {
	raw := appendPlatformCommandSourceVersion(nil, "v1", "v2", time.Now().UTC())
	if len(raw) == 0 {
		t.Fatal("expected history")
	}
	unchanged := appendPlatformCommandSourceVersion(raw, "v2", "v2", time.Now().UTC())
	if string(unchanged) != string(raw) {
		t.Fatal("unchanged source should keep history")
	}
}

func TestSnapshotCommandNames(t *testing.T) {
	names := snapshotCommandNames([]platformSandboxCmdSnapshot{
		{Name: "add"}, {Name: "fetch"},
	})
	if len(names) != 2 || names[0] != "add" {
		t.Fatalf("names=%v", names)
	}
}

func TestKnownActionsIncludesSandboxCommands(t *testing.T) {
	need := []string{
		"sandboxes.commands.get",
		"sandboxes.commands.create",
		"sandboxes.commands.update",
		"sandboxes.commands.delete",
		"sandboxes.commands.validate",
		"sandboxes.commands.test",
		"sandboxes.runtime_stats",
	}
	have := map[string]bool{}
	for _, a := range KnownActions() {
		have[a] = true
	}
	for _, a := range need {
		if !have[a] {
			t.Fatalf("missing platform action %q", a)
		}
	}
}
