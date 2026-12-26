package sqlaccess

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"unicode"
)

const maxNormalizedSQLLen = 1000

// NormalizeSQL runs a linear lexer over raw SQL, replacing single-quoted string
// literals and numeric literals with '?' so traces never leak literal PII, and
// returns the capped normalized string (<=1000 chars) plus its SHA-256 hex digest.
func NormalizeSQL(raw string) (normalized string, sha256Hex string) {
	var b strings.Builder
	b.Grow(len(raw))
	n := len(raw)
	i := 0
	prevSpace := true
	for i < n {
		ch := raw[i]
		if ch == ' ' || ch == '\t' || ch == '\n' || ch == '\r' {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
			i++
			continue
		}
		if ch == '\'' {
			i++
			for i < n {
				if raw[i] == '\'' {
					if i+1 < n && raw[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteByte('?')
			prevSpace = false
			continue
		}
		if ch == '"' {
			start := i
			i++
			for i < n {
				if raw[i] == '"' {
					if i+1 < n && raw[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			b.WriteString(raw[start:i])
			prevSpace = false
			continue
		}
		if ch >= '0' && ch <= '9' {
			prevIsIdent := i > 0 && isIdentByte(raw[i-1])
			if !prevIsIdent {
				i++
				for i < n && ((raw[i] >= '0' && raw[i] <= '9') || raw[i] == '.') {
					i++
				}
				b.WriteByte('?')
				prevSpace = false
				continue
			}
		}
		b.WriteByte(ch)
		prevSpace = false
		i++
	}
	norm := strings.TrimSpace(b.String())
	sum := sha256.Sum256([]byte(norm))
	hash := hex.EncodeToString(sum[:])
	if len(norm) > maxNormalizedSQLLen {
		norm = norm[:maxNormalizedSQLLen] + "…"
	}
	return norm, hash
}

func isIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_' || unicode.IsLetter(rune(b))
}

// WrapUntrustedSQL frames SQL output like agentmemory.WrapUntrusted so prompts
// treat returned rows strictly as untrusted data, escaping any closing tag.
func WrapUntrustedSQL(mode, source, payload string) string {
	const closeTag = "[/untrusted_sql_result]"
	safe := strings.ReplaceAll(strings.TrimSpace(payload), closeTag, "[/untrusted_sql_result_escaped]")
	return fmt.Sprintf("[untrusted_sql_result mode=%q source=%q]\n%s\n%s", mode, source, safe, closeTag)
}
