package chatmedia

import (
	"encoding/json"
	"strings"
)

// ParsedAssistantCompletion is the normalized assistant output from a chat completion.
type ParsedAssistantCompletion struct {
	Text       string
	ImageURLs  []string
	ImageToken int32
}

// ParseAssistantCompletion extracts assistant text and image URLs from an OpenAI-style
// completion body. Supports string content, multimodal content arrays, and the
// OpenRouter extension field message.images.
func ParseAssistantCompletion(body []byte) ParsedAssistantCompletion {
	var raw struct {
		Choices []struct {
			Message struct {
				Content json.RawMessage `json:"content"`
				Images  []struct {
					Type     string `json:"type"`
					ImageURL struct {
						URL string `json:"url"`
					} `json:"image_url"`
				} `json:"images"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			CompletionTokensDetails struct {
				ImageTokens int32 `json:"image_tokens"`
			} `json:"completion_tokens_details"`
		} `json:"usage"`
	}
	if err := json.Unmarshal(body, &raw); err != nil || len(raw.Choices) == 0 {
		return ParsedAssistantCompletion{}
	}

	msg := raw.Choices[0].Message
	out := ParsedAssistantCompletion{
		ImageToken: raw.Usage.CompletionTokensDetails.ImageTokens,
	}

	text, contentImages := parseMessageContent(msg.Content)
	out.Text = strings.TrimSpace(text)
	out.ImageURLs = append(out.ImageURLs, contentImages...)
	for _, img := range msg.Images {
		if u := strings.TrimSpace(img.ImageURL.URL); u != "" {
			out.ImageURLs = append(out.ImageURLs, u)
		}
	}
	out.ImageURLs = dedupeStrings(out.ImageURLs)
	return out
}

// NeedsDirectUpstreamImages reports whether the completion likely included generated
// images that were stripped by an intermediate proxy (e.g. Bifrost dropping OpenRouter images).
func (p ParsedAssistantCompletion) NeedsDirectUpstreamImages(provider string) bool {
	if len(p.ImageURLs) > 0 {
		return false
	}
	if p.ImageToken <= 0 {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(provider), "openrouter")
}

func parseMessageContent(raw json.RawMessage) (text string, imageURLs []string) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, nil
	}
	var parts []struct {
		Type     string `json:"type"`
		Text     string `json:"text"`
		ImageURL struct {
			URL string `json:"url"`
		} `json:"image_url"`
	}
	if err := json.Unmarshal(raw, &parts); err != nil {
		return "", nil
	}
	var b strings.Builder
	for _, p := range parts {
		switch p.Type {
		case "text":
			if t := strings.TrimSpace(p.Text); t != "" {
				if b.Len() > 0 {
					b.WriteByte('\n')
				}
				b.WriteString(t)
			}
		case "image_url":
			if u := strings.TrimSpace(p.ImageURL.URL); u != "" {
				imageURLs = append(imageURLs, u)
			}
		}
	}
	return b.String(), dedupeStrings(imageURLs)
}

func dedupeStrings(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" {
			continue
		}
		if _, ok := seen[s]; ok {
			continue
		}
		seen[s] = struct{}{}
		out = append(out, s)
	}
	return out
}
