package extraction

import (
	"strings"
)

var recursiveSeparators = []string{
	"\n\n",
	"\n",
	". ",
	"? ",
	"! ",
	"; ",
	", ",
	" ",
}

// RecursiveChunk splits text on paragraph/sentence/word boundaries up to chunkSize.
func RecursiveChunk(text string, chunkSize, overlap int) []string {
	text = CleanText(text)
	if text == "" {
		return nil
	}
	if chunkSize <= 0 {
		chunkSize = 800
	}
	if overlap < 0 {
		overlap = 0
	}
	if len(text) <= chunkSize {
		return []string{text}
	}
	parts := splitRecursive(text, chunkSize, recursiveSeparators)
	return mergeWithOverlap(parts, chunkSize, overlap)
}

func splitRecursive(text string, maxSize int, seps []string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if len(text) <= maxSize {
		return []string{text}
	}
	for i, sep := range seps {
		if sep == "" {
			continue
		}
		if !strings.Contains(text, sep) {
			continue
		}
		raw := strings.Split(text, sep)
		var merged []string
		var buf strings.Builder
		flush := func() {
			if buf.Len() == 0 {
				return
			}
			merged = append(merged, strings.TrimSpace(buf.String()))
			buf.Reset()
		}
		for idx, piece := range raw {
			segment := piece
			if idx < len(raw)-1 {
				segment += sep
			}
			segment = strings.TrimSpace(segment)
			if segment == "" {
				continue
			}
			if len(segment) > maxSize {
				flush()
				nextSeps := seps
				if i+1 < len(seps) {
					nextSeps = seps[i+1:]
				}
				merged = append(merged, splitRecursive(segment, maxSize, nextSeps)...)
				continue
			}
			sepLen := len(sep)
			if buf.Len() > 0 && buf.Len()+len(segment) > maxSize {
				flush()
			}
			if buf.Len() > 0 && sepLen > 0 && idx < len(raw)-1 {
				buf.WriteString(sep)
			}
			buf.WriteString(segment)
		}
		flush()
		if len(merged) > 0 {
			return merged
		}
	}
	return hardSplit(text, maxSize)
}

func hardSplit(text string, maxSize int) []string {
	if maxSize <= 0 {
		maxSize = 800
	}
	var out []string
	for start := 0; start < len(text); start += maxSize {
		end := start + maxSize
		if end > len(text) {
			end = len(text)
		}
		out = append(out, text[start:end])
	}
	return out
}

func mergeWithOverlap(parts []string, chunkSize, overlap int) []string {
	if len(parts) == 0 {
		return nil
	}
	var chunks []string
	var current strings.Builder
	flush := func() {
		if current.Len() == 0 {
			return
		}
		chunks = append(chunks, current.String())
		current.Reset()
	}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(p) > chunkSize {
			flush()
			chunks = append(chunks, hardSplit(p, chunkSize)...)
			continue
		}
		if current.Len() > 0 && current.Len()+1+len(p) > chunkSize {
			flush()
		}
		if current.Len() > 0 {
			current.WriteByte(' ')
		}
		current.WriteString(p)
	}
	flush()
	if overlap == 0 || len(chunks) <= 1 {
		return chunks
	}
	out := make([]string, 0, len(chunks))
	for i, c := range chunks {
		if i == 0 {
			out = append(out, c)
			continue
		}
		prev := out[i-1]
		prefix := tailRunes(prev, overlap)
		if prefix == "" {
			out = append(out, c)
			continue
		}
		out = append(out, prefix+c)
	}
	return out
}

func tailRunes(s string, n int) string {
	if n <= 0 || s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	return string(runes[len(runes)-n:])
}
