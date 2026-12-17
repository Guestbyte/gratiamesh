package jobcontrol

import (
	"strings"
)

// IsProviderQuotaError reports LLM/embed provider payment or key-limit failures
// that must not be retried and should trip the kind circuit.
//
// Matches OpenRouter/Bifrost-style messages ("status 402", "client error 403"),
// not bare "403" (RBAC).
func IsProviderQuotaError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	needles := []string{
		"status 402",
		"status 403",
		"client error 402",
		"client error 403",
		"payment required",
		"insufficient credits",
		"credit limit",
		"quota exceeded",
		"key limit",
	}
	for _, n := range needles {
		if strings.Contains(msg, n) {
			return true
		}
	}
	return false
}
