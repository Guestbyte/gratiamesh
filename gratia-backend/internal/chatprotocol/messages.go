package chatprotocol

import (
	"path/filepath"
	"strings"

	"gratia/internal/chatmedia"
	"gratia/internal/db"

	"github.com/cloudwego/eino/schema"
)

// Protocol helpers for OpenAI-compatible clients that declare tools in the
// request body (coding agents, assistants with mandatory tool_use, etc.).
// Selection is len(tools) > 0 — not User-Agent or client name.
// No HTTP, no DB: pure message transformation.
//
// See also chatprotocol/toolkit.go for completion/post-processing helpers.

// IsClientFileMutationTool reports whether the tool is a client-side file
// mutation (write_to_file / apply_diff / insert_content / search_and_replace).
func IsClientFileMutationTool(name string) bool {
	switch strings.TrimSpace(name) {
	case "write_to_file", "apply_diff", "insert_content", "search_and_replace":
		return true
	default:
		return false
	}
}

// ToolClientRetryMarkers identify injected retry scaffolding when the prior
// turn did not emit tool_calls.
var ToolClientRetryMarkers = []string{
	"did not use a tool",
	"Please retry with a tool use",
	"[ERROR]",
}

// ToolClientRetryScaffoldSentinel is stored in sanitized transcripts when a
// tool-client retry blob carries no embedded user task. compactMessages uses
// it to re-run the prior ask instead of returning an empty message list.
const ToolClientRetryScaffoldSentinel = "__gratia_tool_client_retry__"

func IsToolClientRetryScaffoldSentinel(text string) bool {
	return strings.TrimSpace(text) == ToolClientRetryScaffoldSentinel
}

func IsToolClientRetryScaffold(text string) bool {
	text = strings.ToLower(text)
	for _, M := range ToolClientRetryMarkers {
		if strings.Contains(text, strings.ToLower(M)) {
			return true
		}
	}
	return false
}

// CleanToolClientUserContent strips tool-client retry boilerplate and returns
// the embedded user task when present.
func CleanToolClientUserContent(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if !IsToolClientRetryScaffold(text) {
		return text
	}
	parts := strings.Split(text, "\n")
	var Buf strings.Builder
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
		if Buf.Len() > 0 {
			Buf.WriteByte('\n')
		}
		Buf.WriteString(line)
	}
	Out := strings.TrimSpace(Buf.String())
	if Out != "" {
		return Out
	}
	// Fallback: last non-empty paragraph from the blob.
	for _, p := range strings.Split(text, "\n\n") {
		p = strings.TrimSpace(p)
		if p == "" || strings.HasPrefix(p, "#") || strings.HasPrefix(p, "[ERROR]") {
			continue
		}
		Out = p
	}
	return strings.TrimSpace(Out)
}

func ExtractXMLTagContent(text, tag string) string {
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

// ExtractWrappedUserIntent pulls the real user ask from common IDE envelopes
// (<user_message>, <user_query>). Follow-up turns often append a context-only
// <environment_details> block after the actual ask.
func ExtractWrappedUserIntent(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if extracted := ExtractXMLTagContent(text, "user_message"); extracted != "" {
		return extracted
	}
	if extracted := ExtractXMLTagContent(text, "user_query"); extracted != "" {
		return extracted
	}
	if strings.Contains(text, "<environment_details>") &&
		!strings.Contains(text, "<user_message>") &&
		!strings.Contains(text, "<user_query>") {
		return ""
	}
	return text
}

// NormalizeClientFilePath strips whitespace and stray escape artifacts from
// paths before they are sent to tool-declaring clients.
func NormalizeClientFilePath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.Trim(path, "\r\n\t")
	path = strings.TrimSuffix(path, `\n`)
	path = strings.TrimSuffix(path, `\r`)
	return path
}

// ExtractWorkspaceFileList parses <environment_details> file listings from
// tool-declaring client envelopes so paths can be matched case-insensitively.
func ExtractWorkspaceFileList(msgs []*schema.Message) []string {
	seen := make(map[string]struct{})
	var Out []string
	for _, M := range msgs {
		if M == nil {
			continue
		}
		raw := MessageText(M)
		if !strings.Contains(raw, "<environment_details>") {
			continue
		}
		block := ExtractXMLTagContent(raw, "environment_details")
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
			Out = append(Out, line)
		}
	}
	return Out
}

// MatchWorkspaceFile maps a candidate path to the workspace listing when the
// basename matches case-insensitively (todo.md → TODO.md).
func MatchWorkspaceFile(candidate string, workspaceFiles []string) string {
	candidate = NormalizeClientFilePath(candidate)
	if candidate == "" {
		return ""
	}
	if len(workspaceFiles) == 0 {
		return candidate
	}
	candBase := filepath.Base(candidate)
	for _, f := range workspaceFiles {
		f = NormalizeClientFilePath(f)
		if f == candidate {
			return f
		}
	}
	for _, f := range workspaceFiles {
		f = NormalizeClientFilePath(f)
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

// UserIntentFromToolRole returns a user ask embedded in a tool-role turn.
// Plain JSON tool results (attempt_completion, etc.) are ignored.
func UserIntentFromToolRole(text string) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	if !strings.Contains(text, "<user_message>") && !strings.Contains(text, "<user_query>") {
		return ""
	}
	return CleanToolClientUserContent(ExtractWrappedUserIntent(text))
}

func MessageText(M *schema.Message) string {
	if M == nil {
		return ""
	}
	if len(M.UserInputMultiContent) > 0 {
		var B strings.Builder
		for _, p := range M.UserInputMultiContent {
			if p.Type == schema.ChatMessagePartTypeText && strings.TrimSpace(p.Text) != "" {
				if B.Len() > 0 {
					B.WriteByte('\n')
				}
				B.WriteString(p.Text)
			}
		}
		if s := strings.TrimSpace(B.String()); s != "" {
			return s
		}
	}
	return strings.TrimSpace(M.Content)
}

// SanitizeOpenAIAgentMessages drops tool-role rows and normalizes user text
// from OpenAI-compatible clients before agent execution. Tool-role follow-up
// turns with a <user_message> block are promoted to user. Empty assistant rows
// are kept as turn boundaries.
//
// Tool-role rows that contain real Payload (e.g. file contents a tool-declaring
// client fetched on the user's behalf) are PRESERVED as tool-role
// messages so the agent can read them. Without this, file attachments that
// flow through the client's local tool execution would be silently dropped
// before the agent ever sees them. CompactMessagesForToolDrivenClient then
// re-emits the Payload as user-visible context for tool-driven clients.
//
// Multimodal content (UserInputMultiContent) is preserved on user/assistant
// turns so vision-capable agents can still see attached images after the
// text-only normalization pass.
func SanitizeOpenAIAgentMessages(msgs []*schema.Message) []*schema.Message {
	Out := make([]*schema.Message, 0, len(msgs))
	for _, M := range msgs {
		if M == nil {
			continue
		}
		role := string(M.Role)
		rawText := MessageText(M)
		if role == "tool" || role == "function" {
			text := UserIntentFromToolRole(rawText)
			if text == "" {
				// Real tool Payload (e.g. file contents): preserve as
				// tool/function role so CompactMessagesForToolDrivenClient
				// can re-emit it as user-visible context.
				Payload := strings.TrimSpace(M.Content)
				if Payload != "" {
					preserved := &schema.Message{
						Role:    M.Role,
						Content: Payload,
						Name:    M.Name,
					}
					if M.ToolCallID != "" {
						preserved.ToolCallID = M.ToolCallID
					}
					Out = append(Out, preserved)
				}
				continue
			}
			Out = append(Out, &schema.Message{
				Role:    schema.User,
				Content: text,
			})
			continue
		}
		text := ExtractWrappedUserIntent(rawText)
		if M.Role == schema.User {
			rawIntent := ExtractWrappedUserIntent(rawText)
			text = CleanToolClientUserContent(text)
			if text == "" {
				if IsToolClientRetryScaffold(rawIntent) {
					Out = append(Out, &schema.Message{
						Role:    schema.User,
						Content: ToolClientRetryScaffoldSentinel,
					})
				}
				continue
			}
			preserved := &schema.Message{
				Role:    schema.User,
				Content: text,
			}
			// Vision attachments from the client must survive normalization.
			if len(M.UserInputMultiContent) > 0 {
				preserved.UserInputMultiContent = M.UserInputMultiContent
			}
			Out = append(Out, preserved)
			continue
		}
		if M.Role == schema.Assistant {
			preserved := &schema.Message{
				Role:    schema.Assistant,
				Content: text,
			}
			if len(M.UserInputMultiContent) > 0 {
				preserved.UserInputMultiContent = M.UserInputMultiContent
			}
			// Tool calls the client attributed to this assistant turn
			// must survive normalization so CompactMessagesForToolDrivenClient
			// can detect the trailing tool loop. Without this, a tool-declaring
			// transcript like [user, assistant(tool_call), tool(content)]
			// would lose the tool_call and the loop would not be detected.
			if len(M.ToolCalls) > 0 {
				preserved.ToolCalls = M.ToolCalls
			}
			Out = append(Out, preserved)
			continue
		}
		if text == "" {
			continue
		}
		preserved := &schema.Message{
			Role:    M.Role,
			Content: text,
		}
		if len(M.UserInputMultiContent) > 0 {
			preserved.UserInputMultiContent = M.UserInputMultiContent
		}
		Out = append(Out, preserved)
	}
	return Out
}

// CompactMessagesForToolDrivenClient keeps a single clean user turn when the
// caller declared tools. The client ships the whole transcript; the agent only
// needs the latest user ask. Only user messages after the last assistant turn
// are considered so automatic context pings do not re-run the previous question.
//
// When the transcript contains a real tool-loop (assistant tool_call followed
// by a tool message with substantive content, e.g. a client reading a file on
// the user's behalf), the tool result is attached to the kept user message so
// the agent still sees the file contents. Without this, file attachments that
// flow through the client's local tool execution would be silently dropped.
func CompactMessagesForToolDrivenClient(msgs []*schema.Message) []*schema.Message {
	// Branch 1: the transcript ends with a tool loop
	//   user → assistant(tool_call) → tool(content)
	// Keep the originating user message and attach the tool result.
	loop := TrailingToolLoop(msgs)
	if loop != nil {
		if latestIdx, latestText := LatestSubstantiveUserTurn(msgs); latestIdx > loop.originatingIdx && latestText != "" {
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
			if IsToolClientRetryScaffold(text) {
				text = CleanToolClientUserContent(text)
			}
			kept := &schema.Message{Role: schema.User, Content: text}
			if attached := ExtractToolResultAttachment(msgs, loop.toolStart, len(msgs)); attached != "" {
				kept.Content = text + "\n\n" + attached
			}
			return []*schema.Message{kept}
		}
	}

	// Branch 2 (legacy): the last assistant turn is a real response and the
	// client sent a new user turn after it. Keep that new user turn.
	lastAssistant := -1
	for i, M := range msgs {
		if M != nil && M.Role == schema.Assistant {
			lastAssistant = i
		}
	}
	sawRetryScaffoldAfterAssistant := false
	for i := lastAssistant + 1; i < len(msgs); i++ {
		M := msgs[i]
		if M == nil || M.Role != schema.User {
			continue
		}
		if IsToolClientRetryScaffold(strings.TrimSpace(M.Content)) || IsToolClientRetryScaffoldSentinel(M.Content) {
			sawRetryScaffoldAfterAssistant = true
			break
		}
	}
	for i := len(msgs) - 1; i > lastAssistant; i-- {
		M := msgs[i]
		if M == nil || M.Role != schema.User {
			continue
		}
		raw := strings.TrimSpace(M.Content)
		if raw == "" {
			continue
		}
		if IsToolClientRetryScaffoldSentinel(raw) {
			continue
		}
		text := raw
		if IsToolClientRetryScaffold(text) {
			text = CleanToolClientUserContent(text)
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
		if text := LastSubstantiveUserBefore(msgs, lastAssistant); text != "" {
			return []*schema.Message{{Role: schema.User, Content: text}}
		}
	}
	return nil
}

// LastSubstantiveUserBefore walks backward from beforeIdx (inclusive) for the
// most recent non-empty user message that is not pure retry scaffolding.
func LastSubstantiveUserBefore(msgs []*schema.Message, beforeIdx int) string {
	for i := beforeIdx; i >= 0; i-- {
		M := msgs[i]
		if M == nil || M.Role != schema.User {
			continue
		}
		raw := strings.TrimSpace(M.Content)
		if raw == "" || IsToolClientRetryScaffoldSentinel(raw) {
			continue
		}
		text := raw
		if IsToolClientRetryScaffold(text) {
			text = CleanToolClientUserContent(text)
		}
		if text != "" {
			return text
		}
	}
	return ""
}

// LatestSubstantiveUserTurn returns the index and text of the most recent real
// user ask in the transcript (skipping retry scaffolds and sentinels).
func LatestSubstantiveUserTurn(msgs []*schema.Message) (int, string) {
	for i := len(msgs) - 1; i >= 0; i-- {
		M := msgs[i]
		if M == nil || M.Role != schema.User {
			continue
		}
		if IsToolClientRetryScaffoldSentinel(M.Content) {
			continue
		}
		raw := strings.TrimSpace(M.Content)
		if raw == "" {
			continue
		}
		text := raw
		if IsToolClientRetryScaffold(text) {
			text = CleanToolClientUserContent(text)
		}
		if text != "" {
			return i, text
		}
	}
	return -1, ""
}

// ToolLoop describes a real tool loop the client closed locally:
// an assistant tool_call followed by one or more tool messages with
// substantive content.
type ToolLoop struct {
	originatingIdx int // index in msgs of the user message that triggered the chain
	toolStart      int // index in msgs of the FIRST tool message in the chain (use with len(msgs) to capture all tool results)
}

// TrailingToolLoop returns the last tool loop in the transcript (if any).
// A tool loop is a sequence [user, assistant(tool_calls), tool(content)*]
// where the assistant's tool_calls are echoed by the tool messages.
func TrailingToolLoop(msgs []*schema.Message) *ToolLoop {
	for i := len(msgs) - 1; i >= 0; i-- {
		M := msgs[i]
		if M == nil {
			continue
		}
		role := string(M.Role)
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
				return &ToolLoop{
					originatingIdx: j,
					toolStart:      j + 1, // first tool/assistant of the chain
				}
			}
		}
		// Reached the top of the slice without finding a non-loop role.
		// Treat position 0 as the originating message.
		return &ToolLoop{originatingIdx: 0, toolStart: 0}
	}
	return nil
}

// TrailingWriteFileLoopCompleted reports whether the client already executed a
// write_to_file (or similar) and returned a success envelope (created/modified)
// in the most recent tool loop. The next agent turn must use
// attempt_completion, not another write_to_file.
func TrailingWriteFileLoopCompleted(msgs []*schema.Message) bool {
	loop := TrailingToolLoop(msgs)
	if loop == nil {
		return false
	}
	writeCall := false
	for i := loop.toolStart; i < len(msgs); i++ {
		M := msgs[i]
		if M == nil || M.Role != schema.Assistant || len(M.ToolCalls) == 0 {
			continue
		}
		for _, tc := range M.ToolCalls {
			if IsClientFileMutationTool(tc.Function.Name) {
				writeCall = true
				break
			}
		}
	}
	if !writeCall {
		return false
	}
	for i := len(msgs) - 1; i >= loop.toolStart; i-- {
		M := msgs[i]
		if M == nil {
			continue
		}
		role := string(M.Role)
		if role != "tool" && role != "function" {
			continue
		}
		Payload := strings.ToLower(strings.TrimSpace(M.Content))
		if strings.Contains(Payload, `"operation":"created"`) ||
			strings.Contains(Payload, `"operation":"modified"`) {
			return true
		}
	}
	return false
}

// ExtractToolResultAttachment scans the slice [start, end) for tool messages
// that carry substantive Payload (e.g. file contents a tool-declaring client
// fetched on the user's behalf). When at least one such tool
// message exists, the function returns a synthesised context block the agent
// can read directly. Empty / retry-scaffold tool messages are skipped.
func ExtractToolResultAttachment(msgs []*schema.Message, start, end int) string {
	var B strings.Builder
	for i := start; i < end && i < len(msgs); i++ {
		M := msgs[i]
		if M == nil {
			continue
		}
		role := string(M.Role)
		if role != "tool" && role != "function" {
			continue
		}
		Payload := strings.TrimSpace(M.Content)
		if Payload == "" {
			continue
		}
		// Tool results that embed a retry-scaffold <user_message> are
		// already extracted to the user ask by SanitizeOpenAIAgentMessages;
		// skip them here to avoid double inclusion.
		if IsToolClientRetryScaffold(Payload) {
			continue
		}
		// Skip the JSON blobs the client uses as tool protocol envelopes
		// (e.g. `{"result": "..."}` for attempt_completion) when they are
		// the only Payload. Such results are not user-readable context.
		if role == "function" {
			continue
		}
		if B.Len() > 0 {
			B.WriteString("\n\n---\n\n")
		}
		name := strings.TrimSpace(M.Name)
		if name == "" {
			name = "tool"
		}
		B.WriteString(`Contenido del adjunto (` + name + `, ejecutado por el cliente):\n` + Payload)
	}
	return strings.TrimSpace(B.String())
}

// PrepareToolDeclaringClientMessages sanitizes and compacts the transcript for
// tool-declaring clients. Returns nil when compaction yields an empty turn.
func PrepareToolDeclaringClientMessages(raw []*schema.Message) []*schema.Message {
	messages := SanitizeOpenAIAgentMessages(raw)
	if compact := CompactMessagesForToolDrivenClient(messages); len(compact) > 0 {
		return compact
	}
	return nil
}

// PrependAgentSystemPrompt adds the agent's system prompt as the first
// message when it is not already present.
func PrependAgentSystemPrompt(agent db.GratiaAgent, messages []*schema.Message) []*schema.Message {
	if !agent.SystemPrompt.Valid {
		return messages
	}
	sys := strings.TrimSpace(agent.SystemPrompt.String)
	if sys == "" {
		return messages
	}
	if len(messages) > 0 && messages[0] != nil && messages[0].Role == schema.System &&
		strings.TrimSpace(messages[0].Content) == sys {
		return messages
	}
	return append([]*schema.Message{{Role: schema.System, Content: sys}}, messages...)
}

// OpenAISerializeMessages renders an eino transcript back to the OpenAI wire
// shape used by tool-declaring clients (multimodal content arrays preserved).
func OpenAISerializeMessages(msgs []*schema.Message) []map[string]interface{} {
	Out := make([]map[string]interface{}, 0, len(msgs))
	for _, M := range msgs {
		if M == nil {
			continue
		}
		om := map[string]interface{}{"role": string(M.Role)}
		if len(M.UserInputMultiContent) > 0 {
			if parts := chatmedia.EinoPartsToOpenAI(M.UserInputMultiContent); len(parts) > 0 {
				om["content"] = parts
			} else {
				om["content"] = M.Content
			}
		} else {
			om["content"] = M.Content
		}
		if len(M.ToolCalls) > 0 {
			calls := make([]map[string]interface{}, 0, len(M.ToolCalls))
			for _, tc := range M.ToolCalls {
				if strings.TrimSpace(tc.Function.Name) == "" {
					continue
				}
				calls = append(calls, map[string]interface{}{
					"id":   tc.ID,
					"type": "function",
					"function": map[string]interface{}{
						"name":      tc.Function.Name,
						"arguments": tc.Function.Arguments,
					},
				})
			}
			if len(calls) > 0 {
				om["tool_calls"] = calls
			}
		}
		if M.ToolCallID != "" {
			om["tool_call_id"] = M.ToolCallID
		}
		if M.Name != "" {
			om["name"] = M.Name
		}
		Out = append(Out, om)
	}
	return Out
}
