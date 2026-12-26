package runstep

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const maxProgressRunes = 260

// SanitizeProgress normalizes an LLM preamble into a clean, short user-facing
// progress update. It strips markdown prefixes/backticks, removes leaked raw
// tool identifiers, and caps length to ~220 runes.
func SanitizeProgress(raw string, toolNames []string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	// Flatten newlines/tabs into single spaces.
	s = strings.Join(strings.Fields(s), " ")
	// Strip leading markdown headings or bullet markers.
	for {
		trimmed := strings.TrimLeft(s, "#*-•> 	")
		if trimmed == s {
			break
		}
		s = trimmed
	}
	s = strings.ReplaceAll(s, "`", "")
	s = strings.Trim(s, "\"'")

	// Strip any leaked raw tool names (case-insensitive exact token match).
	if len(toolNames) > 0 {
		s = stripRawToolNames(s, toolNames)
	}
	s = strings.Join(strings.Fields(s), " ")
	s = strings.ReplaceAll(s, " .", ".")
	s = strings.ReplaceAll(s, " ,", ",")
	if s == "" || !containsLetter(s) {
		return ""
	}
	if utf8.RuneCountInString(s) > maxProgressRunes {
		s = capProgress(s)
	}
	return s
}

func capProgress(s string) string {
	runes := []rune(s)
	window := runes[:maxProgressRunes]
	lastSent := -1
	for i := len(window) - 1; i >= 0; i-- {
		if window[i] == '.' || window[i] == '!' || window[i] == '?' {
			lastSent = i
			break
		}
	}
	if lastSent+1 >= 40 {
		return strings.TrimSpace(string(window[:lastSent+1]))
	}
	for i := len(window) - 1; i > 0; i-- {
		if window[i] == ' ' {
			return strings.TrimRight(string(window[:i]), " ,;:-") + "…"
		}
	}
	return string(window) + "…"
}

func stripRawToolNames(s string, toolNames []string) string {
	lower := strings.ToLower(s)
	for _, tn := range toolNames {
		tn = strings.TrimSpace(tn)
		if len(tn) < 4 {
			continue
		}
		ltn := strings.ToLower(tn)
		for {
			idx := strings.Index(lower, ltn)
			if idx < 0 {
				break
			}
			// Check word boundaries so we don't mangle ordinary words.
			beforeOK := idx == 0 || !isIdentChar(lower[idx-1])
			afterIdx := idx + len(ltn)
			afterOK := afterIdx >= len(lower) || !isIdentChar(lower[afterIdx])
			if !beforeOK || !afterOK {
				break
			}
			s = s[:idx] + s[afterIdx:]
			lower = lower[:idx] + lower[afterIdx:]
		}
	}
	return s
}

func isIdentChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= '0' && b <= '9') || b == '_'
}

func containsLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

// FallbackProgressLabel returns a friendly, category-based progress message
// without exposing raw tool names or internal IDs.
func FallbackProgressLabel(locale, toolName, delegateAgent string) string {
	es := Normalize(locale) == "es"
	t := strings.ToLower(strings.TrimSpace(toolName))

	if strings.TrimSpace(delegateAgent) != "" || strings.HasPrefix(t, "delegate_") {
		if es {
			return "Consultando con el agente especialista…"
		}
		return "Checking with the specialist agent…"
	}
	switch {
	case strings.Contains(t, "glossary") || strings.Contains(t, "definition") || strings.Contains(t, "certified"):
		if es {
			return "Revisando las definiciones certificadas…"
		}
		return "Checking certified definitions…"
	case strings.HasPrefix(t, "inspect_sql_schema_"):
		if es {
			return "Revisando la estructura de la base de datos…"
		}
		return "Inspecting the database schema…"
	case strings.HasPrefix(t, "query_sql_connection_"):
		if es {
			return "Consultando la base de datos…"
		}
		return "Querying the database…"
	case strings.Contains(t, "data_product") || strings.Contains(t, "duckdb") || strings.Contains(t, "sql") || strings.Contains(t, "query_"):
		if es {
			return "Consultando los datos certificados…"
		}
		return "Querying certified data…"
	case strings.Contains(t, "knowledge") || strings.Contains(t, "search") || strings.Contains(t, "rag") || strings.Contains(t, "document"):
		if es {
			return "Buscando en la base de conocimiento…"
		}
		return "Searching the knowledge base…"
	case strings.Contains(t, "health") || strings.Contains(t, "metric") || strings.Contains(t, "prometheus") || strings.Contains(t, "alert") || strings.Contains(t, "runtime") || strings.Contains(t, "job"):
		if es {
			return "Comprobando el estado del sistema…"
		}
		return "Checking system status…"
	case strings.HasPrefix(t, "gm_"):
		if es {
			return "Revisando la configuración de la plataforma…"
		}
		return "Checking platform configuration…"
	default:
		if es {
			return "Consultando la información necesaria…"
		}
		return "Looking up the required information…"
	}
}
