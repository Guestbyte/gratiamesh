package handlers

// Sandbox command execution timeouts (seconds).
// Default matches runner defaults; max is intentionally tight vs tools (3600).
const (
	defaultSandboxExecutionTimeoutSec = 60
	maxSandboxExecutionTimeoutSec     = 120
)

// sandboxCommandEnabled: omitted JSON → fallback (create defaults true; update keeps existing).
func sandboxCommandEnabled(v *bool, fallback bool) bool {
	if v == nil {
		return fallback
	}
	return *v
}

func normalizeExecutionTimeoutSec(sec int) int32 {
	if sec <= 0 {
		return defaultSandboxExecutionTimeoutSec
	}
	if sec > maxSandboxExecutionTimeoutSec {
		return maxSandboxExecutionTimeoutSec
	}
	return int32(sec)
}
