package agents

import (
	"strings"
	"unicode"
)

const CallAgentToolPrefix = "call_agent_"

// DelegateToolSlug returns a stable, LLM-readable slug for a sub-agent tool name.
func DelegateToolSlug(displayName, indicator string) string {
	if slug := slugify(displayName); slug != "" {
		return slug
	}
	if slug := slugify(indicator); slug != "" {
		return slug
	}
	return "agent"
}

// CallAgentToolName builds the OpenAI function name for delegating to a sub-agent.
func CallAgentToolName(slug string) string {
	slug = strings.Trim(slugify(slug), "_")
	if slug == "" {
		slug = "agent"
	}
	return CallAgentToolPrefix + slug
}

// CallAgentToolNameForAgent prefers the human agent name over the internal indicator.
func CallAgentToolNameForAgent(displayName, indicator string) string {
	return CallAgentToolName(DelegateToolSlug(displayName, indicator))
}

// SubAgentIndicatorFromToolName returns the slug portion of a delegate tool name.
func SubAgentIndicatorFromToolName(toolName string) (string, bool) {
	if !strings.HasPrefix(toolName, CallAgentToolPrefix) {
		return "", false
	}
	slug := strings.TrimPrefix(toolName, CallAgentToolPrefix)
	if slug == "" {
		return "", false
	}
	return slug, true
}

// DelegateToolDescription explains when the supervisor should call a sub-agent.
func DelegateToolDescription(displayName, domainSummary string) string {
	name := strings.TrimSpace(displayName)
	if name == "" {
		name = "sub-agent"
	}
	domain := strings.TrimSpace(domainSummary)
	if domain == "" {
		domain = "its configured knowledge and system prompt"
	}
	return "Delegate to " + name + ". Domain: " + domain + ". Use ONLY for questions clearly within this domain."
}

func slugify(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	var b strings.Builder
	prevUnderscore := false
	for _, r := range raw {
		switch {
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(unicode.ToLower(r))
			prevUnderscore = false
		case r == '-' || r == '_' || unicode.IsSpace(r):
			if !prevUnderscore && b.Len() > 0 {
				b.WriteByte('_')
				prevUnderscore = true
			}
		}
	}
	return strings.Trim(b.String(), "_")
}
