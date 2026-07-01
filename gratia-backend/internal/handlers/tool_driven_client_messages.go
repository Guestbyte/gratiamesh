package handlers

import (
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

// Normalization for OpenAI-compatible callers that declare tools in the request
// body (coding-agent IDEs, assistants with mandatory tool_use, etc.). Selection
// is based on len(tools) > 0 in prepareAgentChatRun — not User-Agent or client
// name. See compactMessagesForToolDrivenClient and sanitizeOpenAIAgentMessages.

// toolClientRetryMarkers identify injected retry scaffolding when the prior
// turn did not emit tool_calls.
var toolClientRetryMarkers = []string{
	"did not use a tool",
	"Please retry with a tool use",
	"[ERROR]",
}

func isToolClientRetryScaffold(text string) bool {
	text = strings.ToLower(text)
	for _, m := range toolClientRetryMarkers {
		if strings.Contains(text, strings.ToLower(m)) {
			return true
		}
	}
	return false
}

// cleanToolClientUserContent strips tool-client retry boilerplate and returns
// the embedded user task when present.
func cleanToolClientUserContent(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if !isToolClientRetryScaffold(text) {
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

// extractWrappedUserIntent pulls the real user ask from common IDE envelopes
// (<user_message>, <user_query>). Follow-up turns often append a context-only
// <environment_details> block after the actual ask.
func extractWrappedUserIntent(text string) string {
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

// userIntentFromToolRole returns a user ask embedded in a tool-role turn.
// Plain JSON tool results (attempt_completion, etc.) are ignored.
func userIntentFromToolRole(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if !strings.Contains(text, "<user_message>") && !strings.Contains(text, "<user_query>") {
		return ""
	}
	return cleanToolClientUserContent(extractWrappedUserIntent(text))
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
// from OpenAI-compatible clients before agent execution. Tool-role follow-up
// turns with a <user_message> block are promoted to user. Empty assistant rows
// are kept as turn boundaries.
//
// Tool-role rows that contain real payload (e.g. file contents a tool-declaring
// client like RooCode fetched on the user's behalf) are PRESERVED as tool-role
// messages so the agent can read them. Without this, file attachments that
// flow through the client's local tool execution would be silently dropped
// before the agent ever sees them. compactMessagesForToolDrivenClient then
// re-emits the payload as user-visible context for tool-driven clients.
//
// Multimodal content (UserInputMultiContent) is preserved on user/assistant
// turns so vision-capable agents can still see attached images after the
// text-only normalization pass.
func sanitizeOpenAIAgentMessages(msgs []*schema.Message) []*schema.Message {
	out := make([]*schema.Message, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		role := string(m.Role)
		rawText := messageText(m)
		if role == "tool" || role == "function" {
			text := userIntentFromToolRole(rawText)
			if text == "" {
				// Real tool payload (e.g. file contents): preserve as
				// tool/function role so compactMessagesForToolDrivenClient
				// can re-emit it as user-visible context.
				payload := strings.TrimSpace(m.Content)
				if payload != "" {
					preserved := &schema.Message{
						Role:    m.Role,
						Content: payload,
						Name:    m.Name,
					}
					if m.ToolCallID != "" {
						preserved.ToolCallID = m.ToolCallID
					}
					out = append(out, preserved)
				}
				continue
			}
			out = append(out, &schema.Message{
				Role:    schema.User,
				Content: text,
			})
			continue
		}
		text := extractWrappedUserIntent(rawText)
		if m.Role == schema.User {
			text = cleanToolClientUserContent(text)
			if text == "" {
				continue
			}
			preserved := &schema.Message{
				Role:    schema.User,
				Content: text,
			}
			// Vision attachments from the client must survive normalization.
			if len(m.UserInputMultiContent) > 0 {
				preserved.UserInputMultiContent = m.UserInputMultiContent
			}
			out = append(out, preserved)
			continue
		}
		if m.Role == schema.Assistant {
			preserved := &schema.Message{
				Role:    schema.Assistant,
				Content: text,
			}
			if len(m.UserInputMultiContent) > 0 {
				preserved.UserInputMultiContent = m.UserInputMultiContent
			}
			// Tool calls the client attributed to this assistant turn
			// must survive normalization so compactMessagesForToolDrivenClient
			// can detect the trailing tool loop. Without this, a RooCode
			// transcript like [user, assistant(tool_call), tool(content)]
			// would lose the tool_call and the loop would not be detected.
			if len(m.ToolCalls) > 0 {
				preserved.ToolCalls = m.ToolCalls
			}
			out = append(out, preserved)
			continue
		}
		if text == "" {
			continue
		}
		preserved := &schema.Message{
			Role:    m.Role,
			Content: text,
		}
		if len(m.UserInputMultiContent) > 0 {
			preserved.UserInputMultiContent = m.UserInputMultiContent
		}
		out = append(out, preserved)
	}
	return out
}

// compactMessagesForToolDrivenClient keeps a single clean user turn when the
// caller declared tools. The client ships the whole transcript; the agent only
// needs the latest user ask. Only user messages after the last assistant turn
// are considered so automatic context pings do not re-run the previous question.
//
// When the transcript contains a real tool-loop (assistant tool_call followed
// by a tool message with substantive content, e.g. RooCode reading a file on
// the user's behalf), the tool result is attached to the kept user message so
// the agent still sees the file contents. Without this, file attachments that
// flow through RooCode's local tool execution would be silently dropped.
func compactMessagesForToolDrivenClient(msgs []*schema.Message) []*schema.Message {
	// Branch 1: the transcript ends with a tool loop
	//   user → assistant(tool_call) → tool(content)
	// Keep the originating user message and attach the tool result.
	loop := trailingToolLoop(msgs)
	if loop != nil {
		originating := msgs[loop.originatingIdx]
		if originating == nil || originating.Role != schema.User {
			// Not a real user-originated loop. Fall through to legacy
			// path so the rest of the transcript is handled normally.
		} else {
			text := strings.TrimSpace(originating.Content)
			if isToolClientRetryScaffold(text) {
				text = cleanToolClientUserContent(text)
			}
			kept := &schema.Message{Role: schema.User, Content: text}
			if attached := extractToolResultAttachment(msgs, loop.toolStart, len(msgs)); attached != "" {
				kept.Content = text + "\n\n" + attached
			}
			return []*schema.Message{kept}
		}
	}

	// Branch 2 (legacy): the last assistant turn is a real response and the
	// client sent a new user turn after it. Keep that new user turn.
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
		if isToolClientRetryScaffold(text) {
			text = cleanToolClientUserContent(text)
			if text == "" {
				continue
			}
		}
		return []*schema.Message{{Role: schema.User, Content: text}}
	}
	return nil
}

// toolLoop describes a real tool loop the client closed locally:
// an assistant tool_call followed by one or more tool messages with
// substantive content.
type toolLoop struct {
	originatingIdx int // index in msgs of the user message that triggered the chain
	toolStart      int // index in msgs of the FIRST tool message in the chain (use with len(msgs) to capture all tool results)
}

// trailingToolLoop returns the last tool loop in the transcript (if any).
// A tool loop is a sequence [user, assistant(tool_calls), tool(content)*]
// where the assistant's tool_calls are echoed by the tool messages.
//
// Real RooCode transcripts frequently chain several loops in a row
// (list_files -> tool result -> read_file -> tool result -> ...). The
// detector walks back from the trailing tool message, skipping over any
// number of (assistant(tool_call) -> tool(content))* pairs, until it
// finds the user message that originated the chain.
func trailingToolLoop(msgs []*schema.Message) *toolLoop {
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m == nil {
			continue
		}
		role := string(m.Role)
		if role != "tool" && role != "function" {
			continue
		}
		// Walk back across consecutive tool/function/assistant(tool_call)
		// turns. Each step either moves past another tool message or, when
		// we hit an assistant turn, verifies it carried tool_calls and then
		// continues to the next loop or stops at the originating user.
		j := i
		for j >= 0 {
			cur := msgs[j]
			if cur == nil {
				return nil
			}
			curRole := string(cur.Role)
			switch curRole {
			case "tool", "function":
				j--
			case string(schema.Assistant):
				if len(cur.ToolCalls) == 0 {
					return nil
				}
				j--
			default:
				// Hit a non-tool, non-assistant role. The previous
				// position is the originating user (or anything that
				// isn't part of the loop chain).
				return &toolLoop{
					originatingIdx: j,
					toolStart:      j + 1, // first tool/assistant of the chain
				}
			}
		}
		// Reached the top of the slice without finding a non-loop role.
		// Treat position 0 as the originating message.
		return &toolLoop{originatingIdx: 0, toolStart: 0}
	}
	return nil
}

// extractToolResultAttachment scans the slice [start, end) for tool messages
// that carry substantive payload (e.g. file contents a tool-declaring client
// like RooCode fetched on the user's behalf). When at least one such tool
// message exists, the function returns a synthesised context block the agent
// can read directly. Empty / retry-scaffold tool messages are skipped.
func extractToolResultAttachment(msgs []*schema.Message, start, end int) string {
	var b strings.Builder
	for i := start; i < end && i < len(msgs); i++ {
		m := msgs[i]
		if m == nil {
			continue
		}
		role := string(m.Role)
		if role != "tool" && role != "function" {
			continue
		}
		payload := strings.TrimSpace(m.Content)
		if payload == "" {
			continue
		}
		// Tool results that embed a retry-scaffold <user_message> are
		// already extracted to the user ask by sanitizeOpenAIAgentMessages;
		// skip them here to avoid double inclusion.
		if isToolClientRetryScaffold(payload) {
			continue
		}
		// Skip the JSON blobs the client uses as tool protocol envelopes
		// (e.g. `{"result": "..."}` for attempt_completion) when they are
		// the only payload. Such results are not user-readable context.
		if role == "function" {
			continue
		}
		if b.Len() > 0 {
			b.WriteString("\n\n---\n\n")
		}
		name := strings.TrimSpace(m.Name)
		if name == "" {
			name = "tool"
		}
		fmt.Fprintf(&b, "Contenido del adjunto (%s, ejecutado por el cliente):\n%s", name, payload)
	}
	return strings.TrimSpace(b.String())
}
