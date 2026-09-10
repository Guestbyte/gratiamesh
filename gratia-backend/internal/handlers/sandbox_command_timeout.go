package handlers

// Sandbox command execution timeouts (seconds).
// Default matches runner defaults; max is intentionally tight vs tools (3600).
const (
	defaultSandboxExecutionTimeoutSec = 60
	maxSandboxExecutionTimeoutSec     = 120
)

func normalizeExecutionTimeoutSec(sec int) int32 {
	if sec <= 0 {
		return defaultSandboxExecutionTimeoutSec
	}
	if sec > maxSandboxExecutionTimeoutSec {
		return maxSandboxExecutionTimeoutSec
	}
	return int32(sec)
}
