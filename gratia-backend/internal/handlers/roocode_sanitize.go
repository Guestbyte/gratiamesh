package handlers

import (
	"strings"

	"github.com/cloudwego/eino/schema"
)

// rooCodeRetryMarkers identify injected retry scaffolding from Roo Code /
// Continue when the prior turn did not emit tool_calls.
var rooCodeRetryMarkers = []string{
	"did not use a tool",
	"Please retry with a tool use",
	"[ERROR]",
}

func isRooCodeRetryScaffold(text string) bool {
	text = strings.ToLower(text)
	for _, m := range rooCodeRetryMarkers {
		if strings.Contains(text, strings.ToLower(m)) {
			return true
		}
	}
	return false
}

// cleanRooCodeUserContent strips Roo Code retry boilerplate and returns the
// embedded user task when present.
func cleanRooCodeUserContent(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if !isRooCodeRetryScaffold(text) {
		return text
	}
	parts := strings.Split(text, "\n")
	var buf strings.Builder
	for _, line := range parts {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(line, "#") ||
			strings.HasPrefix(line, "[ERROR]") ||
			strings.Contains(lower, "tool use is mandatory") ||
			strings.Contains(lower, "please retry with a tool") {
			continue
		}
		if buf.Len() > 0 {
			buf.WriteByte('\n')
		}
		buf.WriteString(line)
	}
	out := strings.TrimSpace(buf.String())
	if out != "" {
		return out
	}
	// Fallback: last non-empty paragraph from the blob.
	for _, p := range strings.Split(text, "\n\n") {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "#") || strings.HasPrefix(p, "[ERROR]") {
			continue
		}
		out = p
	}
	return strings.TrimSpace(out)
}

func extractXMLTagContent(text, tag string) string {
	open := "<" + tag + ">"
	close := "</" + tag + ">"
	start := strings.Index(text, open)
	if start < 0 {
		return ""
	}
	start += len(open)
	end := strings.Index(text[start:], close)
	if end < 0 {
		return strings.TrimSpace(text[start:])
	}
	return strings.TrimSpace(text[start : start+end])
}

// extractRooCodeUserIntent pulls the real user ask from Roo Code / Continue
// message envelopes. New threads send <user_message>; follow-up turns often end
// with a context-only <environment_details> row after the actual ask.
func extractRooCodeUserIntent(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if extracted := extractXMLTagContent(text, "user_message"); extracted != "" {
		return extracted
	}
	if extracted := extractXMLTagContent(text, "user_query"); extracted != "" {
		return extracted
	}
	if strings.Contains(text, "<environment_details>") &&
		!strings.Contains(text, "<user_message>") &&
		!strings.Contains(text, "<user_query>") {
		return ""
	}
	return text
}

// rooCodeUserFromToolContent returns a user ask embedded in a Roo Code tool
// turn. Plain JSON tool results (attempt_completion, etc.) are ignored.
func rooCodeUserFromToolContent(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if !strings.Contains(text, "<user_message>") && !strings.Contains(text, "<user_query>") {
		return ""
	}
	return cleanRooCodeUserContent(extractRooCodeUserIntent(text))
}

func messageText(m *schema.Message) string {
	if m == nil {
		return ""
	}
	if s := strings.TrimSpace(m.Content); s != "" {
		return s
	}
	var b strings.Builder
	for _, p := range m.UserInputMultiContent {
		if p.Type == schema.ChatMessagePartTypeText && strings.TrimSpace(p.Text) != "" {
			if b.Len() > 0 {
				b.WriteByte('\n')
			}
			b.WriteString(p.Text)
		}
	}
	return strings.TrimSpace(b.String())
}

// sanitizeOpenAIAgentMessages drops tool-role rows and normalizes user text
// from OpenAI-compatible clients before agent execution. Roo Code follow-up
// turns often arrive as role=tool with a <user_message> block; those are
// promoted to user. Empty assistant rows are kept as turn boundaries.
func sanitizeOpenAIAgentMessages(msgs []*schema.Message) []*schema.Message {
	out := make([]*schema.Message, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		role := string(m.Role)
		rawText := messageText(m)
		if role == "tool" || role == "function" {
			text := rooCodeUserFromToolContent(rawText)
			if text == "" {
				continue
			}
			out = append(out, &schema.Message{
				Role:    schema.User,
				Content: text,
			})
			continue
		}
		text := extractRooCodeUserIntent(rawText)
		if m.Role == schema.User {
			text = cleanRooCodeUserContent(text)
			if text == "" {
				continue
			}
			out = append(out, &schema.Message{
				Role:    schema.User,
				Content: text,
			})
			continue
		}
		if m.Role == schema.Assistant {
			out = append(out, &schema.Message{
				Role:    schema.Assistant,
				Content: text,
			})
			continue
		}
		if text == "" {
			continue
		}
		out = append(out, &schema.Message{
			Role:    m.Role,
			Content: text,
		})
	}
	return out
}

// compactMessagesForToolDrivenClient keeps a single clean user turn when the
// caller declared tools (Roo Code, Continue, aider). The IDE ships the whole
// coding transcript; the GratiaMesh agent only needs the latest user ask.
// Only user messages after the last assistant turn are considered so automatic
// <environment_details> pings do not re-run the previous question.
func compactMessagesForToolDrivenClient(msgs []*schema.Message) []*schema.Message {
	lastAssistant := -1
	for i, m := range msgs {
		if m != nil && m.Role == schema.Assistant {
			lastAssistant = i
		}
	}
	for i := len(msgs) - 1; i > lastAssistant; i-- {
		m := msgs[i]
		if m == nil || m.Role != schema.User {
			continue
		}
		raw := strings.TrimSpace(m.Content)
		if raw == "" {
			continue
		}
		text := raw
		if isRooCodeRetryScaffold(text) {
			text = cleanRooCodeUserContent(text)
			if text == "" {
				continue
			}
		}
		return []*schema.Message{{Role: schema.User, Content: text}}
	}
	return nil
}
