package extraction

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	reMultiSpace = regexp.MustCompile(`[ \t]+`)
	reMultiNL    = regexp.MustCompile(`\n{3,}`)
	reBareURL    = regexp.MustCompile(`https?://[^\s<>"']+`)
)

// CleanText normalizes extracted document text before chunking.
func CleanText(s string) string {
	s = strings.ToValidUTF8(s, "")
	s = strings.ReplaceAll(s, "\r\n", "\n")
	s = strings.ReplaceAll(s, "\r", "\n")
	s = reMultiNL.ReplaceAllString(s, "\n\n")
	s = reMultiSpace.ReplaceAllString(s, " ")
	s = strings.TrimSpace(s)
	return s
}

// CleanTextAggressive also strips bare URLs (keeps link text in markdown).
func CleanTextAggressive(s string) string {
	s = CleanText(s)
	s = reBareURL.ReplaceAllString(s, "")
	s = strings.TrimSpace(s)
	return collapseSpaces(s)
}

func collapseSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			continue
		}
		prevSpace = false
		b.WriteRune(r)
	}
	return strings.TrimSpace(b.String())
}
