package handlers

import (
	"fmt"
	"path/filepath"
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

// toolClientRetryScaffoldSentinel is stored in sanitized transcripts when a
// tool-client retry blob carries no embedded user task. compactMessages uses
// it to re-run the prior ask instead of returning an empty message list.
const toolClientRetryScaffoldSentinel = "__gratia_tool_client_retry__"

func isToolClientRetryScaffoldSentinel(text string) bool {
	return strings.TrimSpace(text) == toolClientRetryScaffoldSentinel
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

// normalizeClientFilePath strips whitespace and stray escape artifacts from
// paths before they are sent to tool-declaring clients.
func normalizeClientFilePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "\r\n\t")
	path = strings.TrimSuffix(path, `\n`)
	path = strings.TrimSuffix(path, `\r`)
	return path
}

// extractWorkspaceFileList parses <environment_details> file listings from
// tool-declaring client envelopes so paths can be matched case-insensitively.
func extractWorkspaceFileList(msgs []*schema.Message) []string {
	seen := make(map[string]struct{})
	var out []string
	for _, m := range msgs {
		if m == nil {
			continue
		}
		raw := messageText(m)
		if !strings.Contains(raw, "<environment_details>") {
			continue
		}
		block := extractXMLTagContent(raw, "environment_details")
		if block == "" {
			continue
		}
		inFiles := false
		for _, line := range strings.Split(block, "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			if strings.Contains(line, "Current Workspace Directory") && strings.Contains(line, "Files") {
				inFiles = true
				continue
			}
			if !inFiles {
				continue
			}
			if strings.HasPrefix(line, "#") {
				if strings.Contains(strings.ToLower(line), "truncated") {
					continue
				}
				break
			}
			if strings.Contains(strings.ToLower(line), "truncated") {
				continue
			}
			if _, ok := seen[line]; ok {
				continue
			}
			seen[line] = struct{}{}
			out = append(out, line)
		}
	}
	return out
}

// matchWorkspaceFile maps a candidate path to the workspace listing when the
// basename matches case-insensitively (todo.md → TODO.md).
func matchWorkspaceFile(candidate string, workspaceFiles []string) string {
	candidate = normalizeClientFilePath(candidate)
	if candidate == "" {
		return ""
	}
	if len(workspaceFiles) == 0 {
		return candidate
	}
	candBase := filepath.Base(candidate)
	for _, f := range workspaceFiles {
		f = normalizeClientFilePath(f)
		if f == candidate {
			return f
		}
	}
	for _, f := range workspaceFiles {
		f = normalizeClientFilePath(f)
		if strings.EqualFold(filepath.Base(f), candBase) {
			if !strings.Contains(candidate, "/") && !strings.Contains(candidate, "\\") {
				return f
			}
			if strings.EqualFold(f, candidate) {
				return f
			}
		}
	}
	return candidate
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
	if len(m.UserInputMultiContent) > 0 {
		var b strings.Builder
		for _, p := range m.UserInputMultiContent {
			if p.Type == schema.ChatMessagePartTypeText && strings.TrimSpace(p.Text) != "" {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(p.Text)
			}
		}
		if s := strings.TrimSpace(b.String()); s != "" {
			return s
		}
	}
	return strings.TrimSpace(m.Content)
}

// sanitizeOpenAIAgentMessages drops tool-role rows and normalizes user text
// from OpenAI-compatible clients before agent execution. Tool-role follow-up
// turns with a <user_message> block are promoted to user. Empty assistant rows
// are kept as turn boundaries.
//
// Tool-role rows that contain real payload (e.g. file contents a tool-declaring
// client fetched on the user's behalf) are PRESERVED as tool-role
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
			rawIntent := extractWrappedUserIntent(rawText)
			text = cleanToolClientUserContent(text)
			if text == "" {
				if isToolClientRetryScaffold(rawIntent) {
					out = append(out, &schema.Message{
						Role:    schema.User,
						Content: toolClientRetryScaffoldSentinel,
					})
				}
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
			// can detect the trailing tool loop. Without this, a tool-declaring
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
// by a tool message with substantive content, e.g. a client reading a file on
// the user's behalf), the tool result is attached to the kept user message so
// the agent still sees the file contents. Without this, file attachments that
// flow through the client's local tool execution would be silently dropped.
func compactMessagesForToolDrivenClient(msgs []*schema.Message) []*schema.Message {
	// Branch 1: the transcript ends with a tool loop
	//   user → assistant(tool_call) → tool(content)
	// Keep the originating user message and attach the tool result.
	loop := trailingToolLoop(msgs)
	if loop != nil {
		if latestIdx, latestText := latestSubstantiveUserTurn(msgs); latestIdx > loop.originatingIdx && latestText != "" {
			// A newer user ask exists after a completed read loop (e.g. follow-up
			// "crear chiste.md" after answering about TODO.md). Do not re-run the
			// originating question with stale file attachments.
			return []*schema.Message{{Role: schema.User, Content: latestText}}
		}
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
	sawRetryScaffoldAfterAssistant := false
	for i := lastAssistant + 1; i < len(msgs); i++ {
		m := msgs[i]
		if m == nil || m.Role != schema.User {
			continue
		}
		if isToolClientRetryScaffold(strings.TrimSpace(m.Content)) || isToolClientRetryScaffoldSentinel(m.Content) {
			sawRetryScaffoldAfterAssistant = true
			break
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
		if isToolClientRetryScaffoldSentinel(raw) {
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
	// Branch 2b: automated retry ("did not use a tool") often carries
	// no embedded user task. Re-use the last substantive user ask before the
	// assistant turn so we do not drop "hola" and spin on empty transcripts.
	if sawRetryScaffoldAfterAssistant {
		if text := lastSubstantiveUserBefore(msgs, lastAssistant); text != "" {
			return []*schema.Message{{Role: schema.User, Content: text}}
		}
	}
	return nil
}

// lastSubstantiveUserBefore walks backward from beforeIdx (inclusive) for the
// most recent non-empty user message that is not pure retry scaffolding.
func lastSubstantiveUserBefore(msgs []*schema.Message, beforeIdx int) string {
	for i := beforeIdx; i >= 0; i-- {
		m := msgs[i]
		if m == nil || m.Role != schema.User {
			continue
		}
		raw := strings.TrimSpace(m.Content)
		if raw == "" || isToolClientRetryScaffoldSentinel(raw) {
			continue
		}
		text := raw
		if isToolClientRetryScaffold(text) {
			text = cleanToolClientUserContent(text)
		}
		if text != "" {
			return text
		}
	}
	return ""
}

// latestSubstantiveUserTurn returns the index and text of the most recent real
// user ask in the transcript (skipping retry scaffolds and sentinels).
func latestSubstantiveUserTurn(msgs []*schema.Message) (int, string) {
	for i := len(msgs) - 1; i >= 0; i-- {
		m := msgs[i]
		if m == nil || m.Role != schema.User {
			continue
		}
		if isToolClientRetryScaffoldSentinel(m.Content) {
			continue
		}
		raw := strings.TrimSpace(m.Content)
		if raw == "" {
			continue
		}
		text := raw
		if isToolClientRetryScaffold(text) {
			text = cleanToolClientUserContent(text)
		}
		if text != "" {
			return i, text
		}
	}
	return -1, ""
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
// Tool-declaring client transcripts frequently chain several loops in a row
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

// trailingWriteFileLoopCompleted reports whether the client already executed a
// write_to_file (or similar) and returned a success envelope (created/modified)
// in the most recent tool loop. The next agent turn must use
// attempt_completion, not another write_to_file.
func trailingWriteFileLoopCompleted(msgs []*schema.Message) bool {
	loop := trailingToolLoop(msgs)
	if loop == nil {
		return false
	}
	writeCall := false
	for i := loop.toolStart; i < len(msgs); i++ {
		m := msgs[i]
		if m == nil || m.Role != schema.Assistant || len(m.ToolCalls) == 0 {
			continue
		}
		for _, tc := range m.ToolCalls {
			if isClientFileMutationTool(tc.Function.Name) {
				writeCall = true
				break
			}
		}
	}
	if !writeCall {
		return false
	}
	for i := len(msgs) - 1; i >= loop.toolStart; i-- {
		m := msgs[i]
		if m == nil {
			continue
		}
		role := string(m.Role)
		if role != "tool" && role != "function" {
			continue
		}
		payload := strings.ToLower(strings.TrimSpace(m.Content))
		if strings.Contains(payload, `"operation":"created"`) ||
			strings.Contains(payload, `"operation":"modified"`) {
			return true
		}
	}
	return false
}

// extractToolResultAttachment scans the slice [start, end) for tool messages
// that carry substantive payload (e.g. file contents a tool-declaring client
// fetched on the user's behalf). When at least one such tool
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
