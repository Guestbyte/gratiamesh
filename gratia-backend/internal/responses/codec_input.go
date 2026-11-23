package responses

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/cloudwego/eino/schema"
)

var (
	errToolsInRequest = errors.New("tools must not be supplied in Responses body; configure tools on the agent")
)

// RequestBody is the subset of POST /v1/responses we parse in handlers.
type RequestBody struct {
	Model              string          `json:"model"`
	Input              json.RawMessage `json:"input"`
	Instructions       string          `json:"instructions"`
	Stream             bool            `json:"stream"`
	Store              *bool           `json:"store"`
	MaxOutputTokens    *int            `json:"max_output_tokens"`
	PreviousResponseID string          `json:"previous_response_id"`
	Conversation       string          `json:"conversation"`
	Tools              json.RawMessage `json:"tools"`
}

// ParseRequestBody decodes and validates a Responses create payload.
func ParseRequestBody(raw []byte) (RequestBody, error) {
	var body RequestBody
	if err := json.Unmarshal(raw, &body); err != nil {
		return RequestBody{}, fmt.Errorf("invalid JSON body: %w", err)
	}
	if strings.TrimSpace(body.Model) == "" {
		return RequestBody{}, errors.New("model is required")
	}
	if len(body.Tools) > 0 && string(body.Tools) != "null" && string(body.Tools) != "[]" {
		return RequestBody{}, errToolsInRequest
	}
	return body, nil
}

// NormalizeRequestBody applies GratiaMesh rules before upstream passthrough.
func NormalizeRequestBody(raw []byte) ([]byte, RequestBody, error) {
	body, err := ParseRequestBody(raw)
	if err != nil {
		return nil, RequestBody{}, err
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return nil, RequestBody{}, fmt.Errorf("invalid JSON body: %w", err)
	}
	// store: only forward when explicitly true
	if store, ok := payload["store"].(bool); !ok || !store {
		delete(payload, "store")
	}
	if body.MaxOutputTokens != nil && *body.MaxOutputTokens < 16 {
		v := 16
		payload["max_output_tokens"] = v
		body.MaxOutputTokens = &v
	}
	out, err := json.Marshal(payload)
	if err != nil {
		return nil, RequestBody{}, err
	}
	return out, body, nil
}

// InputPreview returns a short string for usage_log metadata.
func InputPreview(input json.RawMessage) string {
	if len(input) == 0 || string(input) == "null" {
		return ""
	}
	if input[0] == '"' {
		var s string
		if json.Unmarshal(input, &s) == nil {
			return truncatePreview(s, 600)
		}
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(input, &blocks) == nil {
		var b strings.Builder
		for _, blk := range blocks {
			switch blk.Type {
			case "input_text":
				b.WriteString(blk.Text)
			case "function_call_output":
				var fc struct {
					Output string `json:"output"`
				}
				_ = json.Unmarshal(input, &fc)
			}
		}
		if b.Len() > 0 {
			return truncatePreview(b.String(), 600)
		}
	}
	return truncatePreview(string(input), 600)
}

func truncatePreview(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}

// EstimateInputTokens approximates prompt size for FinOps pre-check.
func EstimateInputTokens(body RequestBody, raw []byte) int64 {
	var parts []string
	if instr := strings.TrimSpace(body.Instructions); instr != "" {
		parts = append(parts, instr)
	}
	parts = append(parts, flattenInputForEstimate(body.Input)...)
	return estimateRunes(parts...)
}

func flattenInputForEstimate(input json.RawMessage) []string {
	if len(input) == 0 || string(input) == "null" {
		return nil
	}
	if input[0] == '"' {
		var s string
		if json.Unmarshal(input, &s) == nil {
			return []string{s}
		}
		return nil
	}
	var blocks []json.RawMessage
	if err := json.Unmarshal(input, &blocks); err != nil {
		return []string{string(input)}
	}
	out := make([]string, 0, len(blocks))
	for _, blk := range blocks {
		var typed struct {
			Type     string `json:"type"`
			Text     string `json:"text"`
			Output   string `json:"output"`
			ImageURL *struct {
				URL string `json:"url"`
			} `json:"image_url"`
		}
		if json.Unmarshal(blk, &typed) != nil {
			continue
		}
		switch typed.Type {
		case "input_text":
			out = append(out, typed.Text)
		case "function_call_output":
			out = append(out, typed.Output)
		case "input_image":
			if typed.ImageURL != nil {
				out = append(out, typed.ImageURL.URL)
			}
		default:
			out = append(out, string(blk))
		}
	}
	return out
}

func estimateRunes(parts ...string) int64 {
	var n int64
	for _, p := range parts {
		for range p {
			n++
		}
	}
	if n <= 0 {
		return 0
	}
	return (n + 3) / 4
}

// BuildMessagesFromResponseInput converts Responses input + optional history into Eino messages.
func BuildMessagesFromResponseInput(input json.RawMessage, instructions string, history []*schema.Message) ([]*schema.Message, error) {
	msgs := make([]*schema.Message, 0, len(history)+2)
	if len(history) > 0 {
		msgs = append(msgs, history...)
	}
	if instr := strings.TrimSpace(instructions); instr != "" {
		msgs = append(msgs, &schema.Message{Role: schema.System, Content: instr})
	}
	userMsgs, err := inputToMessages(input)
	if err != nil {
		return nil, err
	}
	msgs = append(msgs, userMsgs...)
	if len(msgs) == 0 {
		return nil, errors.New("input is required")
	}
	return msgs, nil
}

func inputToMessages(input json.RawMessage) ([]*schema.Message, error) {
	if len(input) == 0 || string(input) == "null" {
		return nil, errors.New("input is required")
	}
	if input[0] == '"' {
		var s string
		if err := json.Unmarshal(input, &s); err != nil {
			return nil, fmt.Errorf("input: %w", err)
		}
		return []*schema.Message{{Role: schema.User, Content: s}}, nil
	}
	var blocks []json.RawMessage
	if err := json.Unmarshal(input, &blocks); err != nil {
		return nil, fmt.Errorf("input: %w", err)
	}
	out := make([]*schema.Message, 0, len(blocks))
	var userText strings.Builder
	for _, blk := range blocks {
		var head struct {
			Type string `json:"type"`
			Role string `json:"role"`
		}
		if json.Unmarshal(blk, &head) != nil {
			continue
		}
		switch head.Type {
		case "input_text":
			var t struct {
				Text string `json:"text"`
			}
			_ = json.Unmarshal(blk, &t)
			userText.WriteString(t.Text)
		case "function_call_output":
			var fc struct {
				CallID string `json:"call_id"`
				Output string `json:"output"`
			}
			if json.Unmarshal(blk, &fc) != nil {
				continue
			}
			out = append(out, &schema.Message{
				Role:       schema.Tool,
				Content:    fc.Output,
				ToolCallID: fc.CallID,
			})
		case "message":
			var m struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			}
			if json.Unmarshal(blk, &m) != nil {
				continue
			}
			msg := &schema.Message{
				Role:    schema.RoleType(strings.TrimSpace(m.Role)),
				Content: contentRawToString(m.Content),
			}
			if parts := contentRawToMultiParts(m.Content); len(parts) > 0 {
				msg.UserInputMultiContent = parts
			}
			out = append(out, msg)
		case "input_image":
			var img struct {
				ImageURL struct {
					URL string `json:"url"`
				} `json:"image_url"`
				Detail string `json:"detail"`
			}
			if json.Unmarshal(blk, &img) != nil {
				continue
			}
			url := strings.TrimSpace(img.ImageURL.URL)
			if url == "" {
				continue
			}
			part := schema.MessageInputPart{Type: schema.ChatMessagePartTypeImageURL}
			inImg := &schema.MessageInputImage{}
			if strings.HasPrefix(url, "data:") {
				rest := strings.TrimPrefix(url, "data:")
				if semi := strings.Index(rest, ";"); semi > 0 {
					inImg.MIMEType = rest[:semi]
					payload := rest[semi+1:]
					const tag = "base64,"
					if len(payload) > len(tag) && strings.EqualFold(payload[:len(tag)], tag) {
						payload = payload[len(tag):]
					}
					inImg.Base64Data = &payload
				} else {
					inImg.URL = &url
				}
			} else {
				inImg.URL = &url
			}
			part.Image = inImg
			if userText.Len() == 0 && len(out) == 0 {
				out = append(out, &schema.Message{Role: schema.User, UserInputMultiContent: []schema.MessageInputPart{part}})
			} else {
				last := out[len(out)-1]
				if last.Role == schema.User {
					last.UserInputMultiContent = append(last.UserInputMultiContent, part)
				} else {
					out = append(out, &schema.Message{Role: schema.User, UserInputMultiContent: []schema.MessageInputPart{part}})
				}
			}
		default:
			// ignore unknown block types
		}
	}
	if userText.Len() > 0 {
		out = append([]*schema.Message{{Role: schema.User, Content: userText.String()}}, out...)
	}
	return out, nil
}

func contentRawToString(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	if raw[0] == '"' {
		var s string
		_ = json.Unmarshal(raw, &s)
		return s
	}
	var arr []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &arr) == nil {
		var b strings.Builder
		for _, p := range arr {
			if p.Type == "input_text" || p.Type == "output_text" || p.Type == "text" {
				b.WriteString(p.Text)
			}
		}
		return b.String()
	}
	return string(raw)
}

func contentRawToMultiParts(raw json.RawMessage) []schema.MessageInputPart {
	if len(raw) == 0 || raw[0] != '[' {
		return nil
	}
	var arr []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ImageURL *struct {
			URL string `json:"url"`
		} `json:"image_url"`
	}
	if json.Unmarshal(raw, &arr) != nil {
		return nil
	}
	out := make([]schema.MessageInputPart, 0, len(arr))
	for _, p := range arr {
		switch p.Type {
		case "input_text", "text":
			if strings.TrimSpace(p.Text) == "" {
				continue
			}
			txt := p.Text
			out = append(out, schema.MessageInputPart{Type: schema.ChatMessagePartTypeText, Text: txt})
		case "input_image", "image_url":
			if p.ImageURL == nil || strings.TrimSpace(p.ImageURL.URL) == "" {
				continue
			}
			url := p.ImageURL.URL
			inImg := &schema.MessageInputImage{}
			if strings.HasPrefix(url, "data:") {
				rest := strings.TrimPrefix(url, "data:")
				if semi := strings.Index(rest, ";"); semi > 0 {
					inImg.MIMEType = rest[:semi]
					payload := rest[semi+1:]
					const tag = "base64,"
					if len(payload) > len(tag) && strings.EqualFold(payload[:len(tag)], tag) {
						payload = payload[len(tag):]
					}
					inImg.Base64Data = &payload
				} else {
					inImg.URL = &url
				}
			} else {
				inImg.URL = &url
			}
			out = append(out, schema.MessageInputPart{Type: schema.ChatMessagePartTypeImageURL, Image: inImg})
		}
	}
	return out
}

// MessagesToJSON serializes Eino messages for messages_after storage.
func MessagesToJSON(msgs []*schema.Message) ([]byte, error) {
	type stored struct {
		Role       string `json:"role"`
		Content    string `json:"content"`
		ToolCallID string `json:"tool_call_id,omitempty"`
	}
	out := make([]stored, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		out = append(out, stored{
			Role:       string(m.Role),
			Content:    m.Content,
			ToolCallID: m.ToolCallID,
		})
	}
	return json.Marshal(out)
}

// MessagesFromJSON loads messages_after from PG.
func MessagesFromJSON(raw []byte) ([]*schema.Message, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var stored []struct {
		Role       string `json:"role"`
		Content    string `json:"content"`
		ToolCallID string `json:"tool_call_id"`
	}
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, err
	}
	out := make([]*schema.Message, 0, len(stored))
	for _, s := range stored {
		out = append(out, &schema.Message{
			Role:       schema.RoleType(s.Role),
			Content:    s.Content,
			ToolCallID: s.ToolCallID,
		})
	}
	return out, nil
}
