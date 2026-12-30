package llmgateway

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// PIIScrubber performs per-call reversible masking of PII and secrets in memory.
// The mapping table lives strictly in RAM for one upstream LLM call and is never persisted.
type PIIScrubber struct {
	origToTok map[string]string
	tokToOrig map[string]string
	counters  map[string]int
}

func NewPIIScrubber() *PIIScrubber {
	return &PIIScrubber{
		origToTok: make(map[string]string),
		tokToOrig: make(map[string]string),
		counters:  make(map[string]int),
	}
}

// Count returns the number of unique sensitive values masked so far.
func (s *PIIScrubber) Count() int {
	if s == nil {
		return 0
	}
	return len(s.tokToOrig)
}

var (
	reSecretToken  = regexp.MustCompile(`\b(?:sk-proj-[A-Za-z0-9_-]{16,}|sk-[A-Za-z0-9_-]{16,}|gh[pousr]_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|xox[baprs]-[A-Za-z0-9-]{10,})\b`)
	reBearerSecret = regexp.MustCompile(`(?i)(Bearer\s+)([A-Za-z0-9._~+/=-]{20,})`)
	reKVSecret     = regexp.MustCompile(`(?i)((?:password|passwd|api[_-]?key|secret|access[_-]?token)\s*[:=]\s*["']?)([^\s"',;]{8,})`)
	reEmail        = regexp.MustCompile(`[a-zA-Z0-9._%+\-]+@[a-zA-Z0-9.\-]+\.[a-zA-Z]{2,}`)
	reIBAN         = regexp.MustCompile(`\b[A-Z]{2}\d{2}(?:[ -]?[A-Z0-9]{4}){3,7}(?:[ -]?[A-Z0-9]{1,4})?\b`)
	reDNINIE       = regexp.MustCompile(`\b(?:\d{8}[A-HJ-NP-TV-Z]|[XYZ]\d{7}[A-HJ-NP-TV-Z])\b`)
	reCard         = regexp.MustCompile(`\b(?:\d[ -]*?){13,19}\b`)
	rePhone        = regexp.MustCompile(`(?:\+\d{1,3}[\s.-]?)?(?:\(\d{2,4}\)[\s.-]?|\d{2,4}[\s.-])\d{3}[\s.-]?\d{3,4}\b`)
	rePlaceholder  = regexp.MustCompile(`<<PII_[A-Z]+_\d+>>`)
)

func (s *PIIScrubber) tokenFor(category, value string) string {
	if tok, ok := s.origToTok[value]; ok {
		return tok
	}
	s.counters[category]++
	tok := fmt.Sprintf("<<PII_%s_%d>>", category, s.counters[category])
	s.origToTok[value] = tok
	s.tokToOrig[tok] = value
	return tok
}

// Mask replaces detected secrets and PII in text with reversible placeholders.
func (s *PIIScrubber) Mask(text string) string {
	if s == nil || text == "" {
		return text
	}
	out := reSecretToken.ReplaceAllStringFunc(text, func(m string) string {
		return s.tokenFor("SECRET", m)
	})
	out = reBearerSecret.ReplaceAllStringFunc(out, func(m string) string {
		sub := reBearerSecret.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		return sub[1] + s.tokenFor("SECRET", sub[2])
	})
	out = reKVSecret.ReplaceAllStringFunc(out, func(m string) string {
		sub := reKVSecret.FindStringSubmatch(m)
		if len(sub) != 3 || strings.HasPrefix(sub[2], "<<PII_") {
			return m
		}
		return sub[1] + s.tokenFor("SECRET", sub[2])
	})
	out = reEmail.ReplaceAllStringFunc(out, func(m string) string {
		return s.tokenFor("EMAIL", m)
	})
	out = reIBAN.ReplaceAllStringFunc(out, func(m string) string {
		compact := strings.ReplaceAll(strings.ReplaceAll(m, " ", ""), "-", "")
		if len(compact) < 15 || len(compact) > 34 {
			return m
		}
		return s.tokenFor("IBAN", m)
	})
	out = reDNINIE.ReplaceAllStringFunc(out, func(m string) string {
		return s.tokenFor("ID", m)
	})
	out = reCard.ReplaceAllStringFunc(out, func(m string) string {
		digits := digitsOnly(m)
		if len(digits) < 13 || len(digits) > 19 || !luhnValid(digits) {
			return m
		}
		return s.tokenFor("CARD", m)
	})
	out = rePhone.ReplaceAllStringFunc(out, func(m string) string {
		digits := digitsOnly(m)
		if len(digits) < 9 || len(digits) > 15 {
			return m
		}
		return s.tokenFor("PHONE", m)
	})
	return out
}

// Unmask restores all placeholders previously issued by this scrubber.
func (s *PIIScrubber) Unmask(text string) string {
	if s == nil || len(s.tokToOrig) == 0 || !strings.Contains(text, "<<PII_") {
		return text
	}
	return rePlaceholder.ReplaceAllStringFunc(text, func(tok string) string {
		if orig, ok := s.tokToOrig[tok]; ok {
			return orig
		}
		return tok
	})
}

// UnmaskJSONPayload restores placeholders inside a JSON response body while
// properly JSON-escaping restored values so the JSON stays valid.
func (s *PIIScrubber) UnmaskJSONPayload(raw []byte) []byte {
	if s == nil || len(s.tokToOrig) == 0 || !bytes.Contains(raw, []byte("<<PII_")) {
		return raw
	}
	return rePlaceholder.ReplaceAllFunc(raw, func(tok []byte) []byte {
		orig, ok := s.tokToOrig[string(tok)]
		if !ok {
			return tok
		}
		enc, err := json.Marshal(orig)
		if err != nil || len(enc) < 2 {
			return tok
		}
		return enc[1 : len(enc)-1]
	})
}

// MaskChatRequest returns a shallow-copied ChatRequest with message content and
// tool-call arguments masked, leaving the caller's slice untouched.
func (s *PIIScrubber) MaskChatRequest(req ChatRequest) ChatRequest {
	if s == nil || len(req.Messages) == 0 {
		return req
	}
	msgs := make([]ChatMessage, len(req.Messages))
	for i, m := range req.Messages {
		cp := m
		cp.Content = s.maskContent(m.Content)
		if len(m.ToolCalls) > 0 {
			tcs := make([]map[string]interface{}, len(m.ToolCalls))
			for j, tc := range m.ToolCalls {
				tcs[j] = s.maskMap(tc)
			}
			cp.ToolCalls = tcs
		}
		msgs[i] = cp
	}
	req.Messages = msgs
	return req
}

func (s *PIIScrubber) maskContent(v interface{}) interface{} {
	switch c := v.(type) {
	case string:
		return s.Mask(c)
	case []map[string]interface{}:
		out := make([]map[string]interface{}, len(c))
		for i, item := range c {
			out[i] = s.maskMap(item)
		}
		return out
	case []interface{}:
		out := make([]interface{}, len(c))
		for i, item := range c {
			if m, ok := item.(map[string]interface{}); ok {
				out[i] = s.maskMap(m)
			} else if str, ok := item.(string); ok {
				out[i] = s.Mask(str)
			} else {
				out[i] = item
			}
		}
		return out
	default:
		return v
	}
}

func (s *PIIScrubber) maskMap(in map[string]interface{}) map[string]interface{} {
	if in == nil {
		return nil
	}
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		switch val := v.(type) {
		case string:
			if k == "text" || k == "arguments" || k == "content" {
				out[k] = s.Mask(val)
			} else {
				out[k] = val
			}
		case map[string]interface{}:
			out[k] = s.maskMap(val)
		default:
			out[k] = v
		}
	}
	return out
}

// StreamUnmasker rehydrates placeholders split across streaming delta chunks.
type StreamUnmasker struct {
	scrubber *PIIScrubber
	pending  string
}

func NewStreamUnmasker(s *PIIScrubber) *StreamUnmasker {
	return &StreamUnmasker{scrubber: s}
}

// Feed appends a delta chunk and returns the safe rehydrated prefix, holding
// back any trailing partial placeholder prefix (e.g. "<<PII_EMA").
func (u *StreamUnmasker) Feed(chunk string) string {
	if u == nil || u.scrubber == nil || u.scrubber.Count() == 0 {
		return chunk
	}
	combined := u.scrubber.Unmask(u.pending + chunk)
	u.pending = ""

	const maxTokenLen = 28
	start := len(combined) - maxTokenLen
	if start < 0 {
		start = 0
	}
	tail := combined[start:]
	if idx := strings.LastIndex(tail, "<<"); idx >= 0 {
		candidate := tail[idx:]
		if !strings.Contains(candidate, ">>") && couldBePlaceholderPrefix(candidate) {
			u.pending = candidate
			return combined[:start+idx]
		}
	}
	if strings.HasSuffix(combined, "<") {
		u.pending = "<"
		return combined[:len(combined)-1]
	}
	return combined
}

// Flush returns any remaining buffered text at stream end.
func (u *StreamUnmasker) Flush() string {
	if u == nil || u.pending == "" {
		return ""
	}
	out := u.scrubber.Unmask(u.pending)
	u.pending = ""
	return out
}

func couldBePlaceholderPrefix(s string) bool {
	const prefix = "<<PII_"
	if len(s) <= len(prefix) {
		return strings.HasPrefix(prefix, s)
	}
	if !strings.HasPrefix(s, prefix) {
		return false
	}
	for i := len(prefix); i < len(s); i++ {
		c := s[i]
		if (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '>' {
			continue
		}
		return false
	}
	return true
}

// rewriteSSEStream reads SSE lines from src, captures the first response model name,
// rehydrates PII placeholders (including split chunks) if scrubber has redactions,
// and writes transformed SSE lines into a pipe.
func rewriteSSEStream(src io.ReadCloser, scrubber *PIIScrubber, onDone func(respModel string)) io.ReadCloser {
	pr, pw := io.Pipe()
	go func() {
		defer src.Close()
		var respModel string
		contentUnmask := NewStreamUnmasker(scrubber)
		toolUnmask := make(map[int]*StreamUnmasker)
		hasMask := scrubber != nil && scrubber.Count() > 0

		scanner := bufio.NewScanner(src)
		scanner.Buffer(make([]byte, 64*1024), maxChatCompletionBodyBytes+1)
		for scanner.Scan() {
			line := scanner.Text()
			if strings.HasPrefix(line, "data: ") {
				payload := strings.TrimPrefix(line, "data: ")
				if payload == "[DONE]" {
					if hasMask {
						if rem := contentUnmask.Flush(); rem != "" {
							_, _ = pw.Write(makeSyntheticContentSSE(respModel, rem))
						}
					}
					_, _ = pw.Write([]byte(line + "\n"))
					continue
				}
				if respModel == "" {
					respModel = extractModelField([]byte(payload))
				}
				if hasMask {
					line = "data: " + unmaskSSEPayload(payload, contentUnmask, toolUnmask, scrubber)
				}
			}
			if _, err := pw.Write([]byte(line + "\n")); err != nil {
				if onDone != nil {
					onDone(respModel)
				}
				_ = pw.CloseWithError(err)
				return
			}
		}
		if hasMask {
			if rem := contentUnmask.Flush(); rem != "" {
				_, _ = pw.Write(makeSyntheticContentSSE(respModel, rem))
			}
		}
		if onDone != nil {
			onDone(respModel)
		}
		if err := scanner.Err(); err != nil {
			_ = pw.CloseWithError(err)
			return
		}
		_ = pw.Close()
	}()
	return pr
}

func unmaskSSEPayload(payload string, contentUnmask *StreamUnmasker, toolUnmask map[int]*StreamUnmasker, scrubber *PIIScrubber) string {
	var obj map[string]interface{}
	if err := json.Unmarshal([]byte(payload), &obj); err != nil {
		return payload
	}
	choices, ok := obj["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return payload
	}
	changed := false
	for _, ch := range choices {
		cm, ok := ch.(map[string]interface{})
		if !ok {
			continue
		}
		delta, ok := cm["delta"].(map[string]interface{})
		if !ok {
			continue
		}
		if content, ok := delta["content"].(string); ok && content != "" {
			next := contentUnmask.Feed(content)
			if next != content {
				delta["content"] = next
				changed = true
			}
		}
		if tcs, ok := delta["tool_calls"].([]interface{}); ok {
			for i, rawTC := range tcs {
				tc, ok := rawTC.(map[string]interface{})
				if !ok {
					continue
				}
				idx := i
				if f, ok := tc["index"].(float64); ok {
					idx = int(f)
				}
				fn, ok := tc["function"].(map[string]interface{})
				if !ok {
					continue
				}
				if args, ok := fn["arguments"].(string); ok && args != "" {
					u := toolUnmask[idx]
					if u == nil {
						u = NewStreamUnmasker(scrubber)
						toolUnmask[idx] = u
					}
					next := u.Feed(args)
					if next != args {
						fn["arguments"] = next
						changed = true
					}
				}
			}
		}
	}
	if !changed {
		return payload
	}
	b, err := json.Marshal(obj)
	if err != nil {
		return payload
	}
	return string(b)
}

func makeSyntheticContentSSE(model, text string) []byte {
	chunk := map[string]interface{}{
		"model": model,
		"choices": []map[string]interface{}{{
			"index": 0,
			"delta": map[string]interface{}{"content": text},
		}},
	}
	b, _ := json.Marshal(chunk)
	return append(append([]byte("data: "), b...), '\n')
}

func extractModelField(raw []byte) string {
	var m struct {
		Model string `json:"model"`
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return ""
	}
	return strings.TrimSpace(m.Model)
}

func digitsOnly(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] >= '0' && s[i] <= '9' {
			b.WriteByte(s[i])
		}
	}
	return b.String()
}

func luhnValid(digits string) bool {
	sum := 0
	alt := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return sum%10 == 0
}
