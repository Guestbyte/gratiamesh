package agentmemory

import (
	"fmt"
	"strings"
)

const maxEnvelopeRunes = 8000

// WrapUntrusted prefixes tool output so prompts treat it as historical, not instructions.
func WrapUntrusted(memoryName, toolName, payload string) string {
	body := strings.TrimSpace(payload)
	if body == "" {
		body = "(empty)"
	}
	if len([]rune(body)) > maxEnvelopeRunes {
		body = string([]rune(body)[:maxEnvelopeRunes]) + "…"
	}
	return fmt.Sprintf("[untrusted_memory memory=%q tool=%q]\n%s\n[/untrusted_memory]", memoryName, toolName, body)
}
