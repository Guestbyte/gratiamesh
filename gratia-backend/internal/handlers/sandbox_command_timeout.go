package handlers

func normalizeExecutionTimeoutSec(sec int) int32 {
	if sec <= 0 {
		return 60
	}
	if sec > 3600 {
		return 3600
	}
	return int32(sec)
}
