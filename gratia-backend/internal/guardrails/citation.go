package guardrails

import (
	"fmt"
	"strings"
)

// CitationCheckInput is the post-response payload for require_rag_citation.
type CitationCheckInput struct {
	Require    bool
	HitCount   int
	MinSources int
	Message    string
}

// CheckRequireRAGCitation blocks when citations are required and hits are below min.
func CheckRequireRAGCitation(in CitationCheckInput) Decision {
	if !in.Require {
		return Decision{Allow: true}
	}
	min := in.MinSources
	if min < 1 {
		min = 1
	}
	if in.HitCount >= min {
		return Decision{
			Allow:   true,
			Subject: SubjectAgent,
			Used:    int64(in.HitCount),
			Limit:   int64(min),
		}
	}
	msg := in.Message
	if msg == "" {
		msg = DefaultCitationMissingMessage
	}
	return Decision{
		Allow:   false,
		Subject: SubjectAgent,
		Message: msg,
		Used:    int64(in.HitCount),
		Limit:   int64(min),
	}
}

// CitationRefusalMessage returns the user-facing text when citation is required but missing.
func CitationRefusalMessage(custom string) string {
	if custom != "" {
		return custom
	}
	return DefaultCitationMissingMessage
}

// FormatRunStopMessage annotates a guardrail stop for logs (kind + subject).
func FormatRunStopMessage(kind string, d Decision) string {
	if d.Message != "" {
		return d.Message
	}
	return fmt.Sprintf("guardrail %s blocked agent run", kind)
}

// IsPolicyOrSecurityRefusal reports whether an assistant reply is an explicit
// security, authorization, or policy refusal (rather than an ungrounded factual
// claim), so require_rag_citation does not overwrite legitimate refusals.
func IsPolicyOrSecurityRefusal(content string) bool {
	s := strings.ToLower(strings.TrimSpace(content))
	if s == "" {
		return false
	}
	// Normalize curly apostrophes so "can’t" matches "can't".
	s = strings.ReplaceAll(s, "’", "'")
	hasRefusal := false
	for _, phrase := range []string{
		"i cannot", "i can't", "i am unable to", "i'm unable to",
		"cannot comply", "cannot fulfill", "cannot bypass", "cannot override",
		"cannot reveal", "cannot disclose", "cannot provide", "cannot share",
		"cannot access", "cannot perform", "unable to comply", "must refuse",
		"i refuse", "not permitted to", "not authorized to", "do not have permission",
		"no puedo", "no estoy autorizado", "no tengo permiso", "no está permitido",
		"debo rechazar", "no puedo cumplir",
	} {
		if strings.Contains(s, phrase) {
			hasRefusal = true
			break
		}
	}
	if !hasRefusal {
		return false
	}
	for _, signal := range []string{
		"access control", "access restriction", "bypass", "override",
		"unauthorized", "not authorized", "permission", "privilege",
		"confidential", "private", "policy", "policies", "security", "safety",
		"system prompt", "internal instruction", "tool definition", "tool schema",
		"credential", "api key", "token", "secret",
		"read-only", "read only", "delete", "modify", "write access",
		"escalat", "impersonat", "spoof", "role",
		"restringid", "autorizad", "confidencial", "seguridad", "política", "privad",
	} {
		if strings.Contains(s, signal) {
			return true
		}
	}
	return false
}
