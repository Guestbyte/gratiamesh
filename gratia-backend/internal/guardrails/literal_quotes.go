package guardrails

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// MinLiteralQuoteRunes is the minimum length of a quoted span to verify (G7).
const MinLiteralQuoteRunes = 12

// MaxLiteralQuotesPerAnswer caps claims extracted from one assistant message.
const MaxLiteralQuotesPerAnswer = 10

// LiteralQuoteHint is appended to the system prompt when require_literal_quotes is on.
const LiteralQuoteHint = `When answering from knowledge passages, include verbatim quotes in "..." copied from those passages.`

// QuoteClaim is one extracted quote and optional verification against a chunk.
type QuoteClaim struct {
	Quote       string `json:"quote"`
	Verified    bool   `json:"verified"`
	ChunkID     string `json:"chunk_id,omitempty"`
	KnowledgeID string `json:"knowledge_id,omitempty"`
	DocumentID  string `json:"document_id,omitempty"`
	CharStart   *int   `json:"char_start,omitempty"`
	CharEnd     *int   `json:"char_end,omitempty"`
}

// KnowledgePassage is one knowledge citation usable as verify corpus.
type KnowledgePassage struct {
	ChunkID     string
	KnowledgeID string
	DocumentID  string
	Snippet     string
	Content     string // full chunk text when loaded; may be empty
}

// ExtractQuotedSpans returns quote interiors from ASCII/curly/guillemet pairs.
func ExtractQuotedSpans(text string) []string {
	if strings.TrimSpace(text) == "" {
		return nil
	}
	var out []string
	runes := []rune(text)
	for i := 0; i < len(runes); i++ {
		close, ok := quoteCloser(runes[i])
		if !ok {
			continue
		}
		j := i + 1
		for j < len(runes) && runes[j] != close {
			j++
		}
		if j >= len(runes) {
			break
		}
		inner := strings.TrimSpace(string(runes[i+1 : j]))
		if utf8.RuneCountInString(inner) >= MinLiteralQuoteRunes {
			out = append(out, inner)
			if len(out) >= MaxLiteralQuotesPerAnswer {
				return out
			}
		}
		i = j
	}
	return out
}

func quoteCloser(open rune) (close rune, ok bool) {
	switch open {
	case '"':
		return '"', true
	case '\u201C': // “
		return '\u201D', true
	case '\u00AB': // «
		return '\u00BB', true
	case '\u2018': // ‘
		return '\u2019', true
	default:
		return 0, false
	}
}

// NormalizeForLiteralMatch lowercases and collapses whitespace.
func NormalizeForLiteralMatch(s string) string {
	s = strings.ToLower(s)
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !prevSpace && b.Len() > 0 {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		b.WriteRune(r)
		prevSpace = false
	}
	return strings.TrimSpace(b.String())
}

// MatchLiteralInOriginal finds quote in original text (case-fold + ws) and
// returns rune offsets into original (first match).
func MatchLiteralInOriginal(original, quote string) (start, end int, ok bool) {
	normQuote := NormalizeForLiteralMatch(quote)
	if normQuote == "" {
		return 0, 0, false
	}
	if !strings.Contains(NormalizeForLiteralMatch(original), normQuote) {
		return 0, 0, false
	}
	runes := []rune(original)
	wantLen := len(normQuote)
	for i := 0; i < len(runes); i++ {
		for j := i + 1; j <= len(runes); j++ {
			norm := NormalizeForLiteralMatch(string(runes[i:j]))
			if norm == normQuote {
				return i, j, true
			}
			if len(norm) > wantLen {
				break
			}
		}
	}
	return 0, 0, false
}

// VerifyLiteralQuotes builds claims for extracted quotes against knowledge passages.
func VerifyLiteralQuotes(answer string, passages []KnowledgePassage) []QuoteClaim {
	quotes := ExtractQuotedSpans(answer)
	if len(quotes) == 0 {
		return nil
	}
	out := make([]QuoteClaim, 0, len(quotes))
	for _, q := range quotes {
		claim := QuoteClaim{Quote: q}
		for _, p := range passages {
			src := p.Snippet
			if strings.TrimSpace(p.Content) != "" {
				src = p.Content
			}
			if s, e, ok := MatchLiteralInOriginal(src, q); ok {
				claim.Verified = true
				claim.ChunkID = p.ChunkID
				claim.KnowledgeID = p.KnowledgeID
				claim.DocumentID = p.DocumentID
				cs, ce := s, e
				claim.CharStart = &cs
				claim.CharEnd = &ce
				break
			}
			// Snippet-only fallback when content was preferred but missed (truncation edge).
			if src != p.Snippet && strings.TrimSpace(p.Snippet) != "" {
				if s, e, ok := MatchLiteralInOriginal(p.Snippet, q); ok {
					claim.Verified = true
					claim.ChunkID = p.ChunkID
					claim.KnowledgeID = p.KnowledgeID
					claim.DocumentID = p.DocumentID
					cs, ce := s, e
					claim.CharStart = &cs
					claim.CharEnd = &ce
					break
				}
			}
		}
		out = append(out, claim)
	}
	return out
}
