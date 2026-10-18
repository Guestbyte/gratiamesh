package webhooks

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"unicode/utf8"
)

var headerPlaceholder = regexp.MustCompile(`\{\{header:([^}]+)\}\}`)

// Render expands message_template placeholders and optional system_prefix.
// Placeholders: {{body}}, {{body_json}}, {{header:Name}}.
func Render(template string, body []byte, headers http.Header, systemPrefix string) (string, error) {
	if template == "" {
		template = "{{body}}"
	}
	bodyStr := bodyAsUTF8(body)
	bodyJSON := bodyAsCompactJSON(body)

	out := template
	out = strings.ReplaceAll(out, "{{body_json}}", bodyJSON)
	out = strings.ReplaceAll(out, "{{body}}", bodyStr)
	out = headerPlaceholder.ReplaceAllStringFunc(out, func(m string) string {
		sub := headerPlaceholder.FindStringSubmatch(m)
		if len(sub) < 2 {
			return ""
		}
		name := strings.TrimSpace(sub[1])
		if name == "" {
			return ""
		}
		return headers.Get(name)
	})

	prefix := strings.TrimSpace(systemPrefix)
	if prefix == "" {
		return out, nil
	}
	if out == "" {
		return prefix, nil
	}
	return prefix + "\n\n" + out, nil
}

// SystemPrefixFromConfig reads action_config.system_prefix when present.
func SystemPrefixFromConfig(actionConfig []byte) string {
	if len(actionConfig) == 0 {
		return ""
	}
	var cfg struct {
		SystemPrefix string `json:"system_prefix"`
	}
	if err := json.Unmarshal(actionConfig, &cfg); err != nil {
		return ""
	}
	return strings.TrimSpace(cfg.SystemPrefix)
}

func bodyAsUTF8(body []byte) string {
	if len(body) == 0 {
		return ""
	}
	if utf8.Valid(body) {
		return string(body)
	}
	return "[binary]"
}

func bodyAsCompactJSON(body []byte) string {
	trim := bytes.TrimSpace(body)
	if len(trim) == 0 {
		return ""
	}
	var v any
	if err := json.Unmarshal(trim, &v); err != nil {
		return ""
	}
	compact, err := json.Marshal(v)
	if err != nil {
		return ""
	}
	return string(compact)
}

// ValidateTemplate is a soft check: empty templates get a default at render time.
func ValidateTemplate(template string) error {
	if strings.Contains(template, "{{") && !strings.Contains(template, "}}") {
		return fmt.Errorf("webhooks: unbalanced template placeholder")
	}
	return nil
}
