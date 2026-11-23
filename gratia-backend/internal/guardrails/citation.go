package guardrails

import "fmt"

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
