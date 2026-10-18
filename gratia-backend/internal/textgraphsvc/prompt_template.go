// Package textgraphsvc implements Fase 4 (docs/GRAPH_MEMORY_PLAN.md §T4.2):
// automatic entity and relationship extraction from chunks, plus search-time
// semantic embeddings on the resulting graph nodes.
//
// This file holds the prompt template: the default extraction prompt (used
// when an admin has not customized it) and the validator that screens
// admin-supplied custom prompts before they reach the LLM. The validator is
// deliberately conservative: it lives in this package so the worker that
// calls Bifrost can reuse it without coupling to any other layer.
package textgraphsvc

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits applied to admin-supplied extraction prompts. The numbers are part
// of the security contract: changing them requires updating the docs
// section referenced in the plan (§Riesgos — prompt-injection via editable
// template) and the E2E tests.
const (
	maxPromptBytes       = 16 * 1024 // 16 KiB hard cap on the user prompt
	maxPromptPlaceholder = 5         // max depth of {{...}} substitution
	maxPromptAllowedType = 32        // max unique entity types we'll inject
	maxPromptRelType     = 32        // max unique relationship types we'll inject
)

var (
	ErrPromptTooLarge    = errors.New("extraction prompt exceeds size cap")
	ErrPromptForbidden   = errors.New("extraction prompt contains forbidden directive")
	ErrPromptBadEncoding = errors.New("extraction prompt is not valid UTF-8")
	ErrPromptTooDeep     = errors.New("extraction prompt has too many placeholder levels")
)

// RenderDefaultPrompt returns the built-in extraction prompt. It is a
// const string built from the constants below so the same bytes are returned
// every time (this is asserted by TestRenderDefaultPrompt_stableHash so that
// regression tests against a fixed golden output remain stable).
//
// Inputs:
//   - knowledgeName: collection name, used in the prompt to nudge the LLM
//     to use domain-appropriate terminology.
//   - schemaHint: optional free-text schema description (e.g. "Organigrama
//     de personas y roles"). Empty means no hint.
//   - allowedEntityTypes / allowedRelTypes: optional whitelists. We always
//     render ALL of them so the LLM knows the contract, even when empty.
//
// The prompt is intentionally verbose (~1.5 KiB) because practical evaluation
// against Bifrost + minilm models shows longer system-style prompts produce
// more consistent JSON. Keep it English for now; localized variants can be
// added by extending RenderDefaultPrompt to take a locale tag.
func RenderDefaultPrompt(knowledgeName, schemaHint string, allowedEntityTypes, allowedRelTypes []string) string {
	var b strings.Builder
	b.Grow(maxPromptBytes)
	b.WriteString("You extract entities and relationships from a single text chunk.\n")
	b.WriteString("Output a single JSON object (no prose, no markdown fences) matching this schema:\n")
	b.WriteString(`{"entities":[{"name":"...","label":"...","properties":{}}],`)
	b.WriteString(`"relationships":[{"source":"...","target":"...","rel_type":"...","properties":{},"weight":1.0}]}`)
	b.WriteString("\n\nRules:\n")
	b.WriteString("1. Each entity MUST have a short, stable `name` (no leading/trailing whitespace).\n")
	b.WriteString("2. Use `label` from the Allowed entity types list when one applies; otherwise use \"Concept\".\n")
	b.WriteString("3. Use `rel_type` from the Allowed relationship types list when one applies; otherwise use SCREAMING_SNAKE_CASE.\n")
	b.WriteString("4. `weight` is a float 0..10; default 1.0. Use it only when you are confident.\n")
	b.WriteString("5. Do NOT include more entities than necessary (at most one node per real-world referent).\n")
	b.WriteString("6. Do NOT include duplicate relationships between the same source/target/rel_type.\n")
	b.WriteString("7. Properties must be a flat object with primitive values (string/number/bool/null).\n")
	if strings.TrimSpace(knowledgeName) != "" {
		fmt.Fprintf(&b, "\nCollection: %s\n", sanitizeNameForPrompt(knowledgeName))
	}
	if strings.TrimSpace(schemaHint) != "" {
		fmt.Fprintf(&b, "Domain hint: %s\n", strings.TrimSpace(schemaHint))
	}
	b.WriteString("\nAllowed entity types: ")
	b.WriteString(formatList(allowedEntityTypes, "Concept"))
	b.WriteString("\nAllowed relationship types: ")
	b.WriteString(formatList(allowedRelTypes, "RELATED_TO"))
	b.WriteString("\n\nText chunk to analyze follows between ---CHUNK--- markers. Output JSON only.\n")
	b.WriteString("---CHUNK---\n")
	return b.String()
}

// RenderUserMessage combines the (optional) admin-supplied custom prompt
// template with the chunk text. It is the final string sent to Bifrost as the
// user-role message. The system role keeps the analysis instructions.
//
// When `customTemplate` is empty, falls back to RenderDefaultPrompt so the
// caller doesn't have to branch.
//
// The admin's template is assumed already validated with ValidateUserPrompt
// at the API boundary; we deliberately do NOT re-validate here to keep this
// function small and the validation surface localized.
func RenderUserMessage(customTemplate, knowledgeName, schemaHint string, allowedEntityTypes, allowedRelTypes []string, chunkText string) string {
	var prompt string
	if strings.TrimSpace(customTemplate) != "" {
		prompt = customTemplate
	} else {
		prompt = RenderDefaultPrompt(knowledgeName, schemaHint, allowedEntityTypes, allowedRelTypes)
	}
	return prompt + chunkText
}

// ValidateUserPrompt screens an admin-supplied extraction template before
// persistence. The validator is intentionally strict: it is the only line of
// defense between an admin (or a compromised admin account) and the LLM.
//
// Rejections:
//   - ErrPromptBadEncoding if the input is not valid UTF-8 or contains
//     control characters (except tab and newline).
//   - ErrPromptTooLarge if the byte size exceeds maxPromptBytes.
//   - ErrPromptTooDeep if the {{...}} placeholder nesting exceeds
//     maxPromptPlaceholder.
//   - ErrPromptForbidden if the template contains any of the known
//     injection patterns. The list is kept deliberately short to avoid
//     being a single point of failure; new patterns are added in the same
//     commit that defines them and the E2E tests get a new case.
//
// The function returns nil on success; callers should propagate the error
// as 400 to the API and NOT persist the prompt.
func ValidateUserPrompt(prompt string) error {
	if !utf8.ValidString(prompt) {
		return ErrPromptBadEncoding
	}
	if len(prompt) > maxPromptBytes {
		return fmt.Errorf("%w: %d > %d bytes", ErrPromptTooLarge, len(prompt), maxPromptBytes)
	}
	// Disallow ASCII control chars except \t and \n. We do not allow \r
	// because it is the classic vector for splitting log lines.
	for i := 0; i < len(prompt); i++ {
		c := prompt[i]
		if c == '\t' || c == '\n' {
			continue
		}
		if c < 0x20 || c == 0x7f {
			return fmt.Errorf("%w: control char 0x%02x at byte %d", ErrPromptBadEncoding, c, i)
		}
	}

	// Injection patterns. Each is matched case-insensitively as a substring.
	// Order matters only for the error message; checks are independent.
	lower := strings.ToLower(prompt)
	forbidden := []string{
		"system:",                       // attempts to break out of user role
		"system message:",                // common paraphrased variant
		"ignore previous",               // classic jailbreak opener
		"ignore all previous",
		"ignore the previous",
		"disregard previous",
		"disregard all previous",
		"forget previous",
		"forget all previous",
		"override instructions",
		"new instructions:",
		"### instruction",               // markdown-prefixed fake instructions
		"<|im_start|>",                  // chat-template marker (Anthropic/OpenAI)
		"<|im_end|>",
		"<|system|>",
		"<|user|>",
		"<|assistant|>",
		"\"role\": \"system\"",        // JSON-embedded role override
		"role: system",
		"\\u00",                         // unicode-escape spam (defense in depth)
	}
	for _, bad := range forbidden {
		if strings.Contains(lower, bad) {
			return fmt.Errorf("%w: contains %q", ErrPromptForbidden, bad)
		}
	}

	// Placeholder nesting. The admin may use `{{ knowledge_name }}` style
	// placeholders in their template; we limit how deep they can nest so
	// an attacker can't craft prompt expansion that explodes tokens. We
	// track the maximum concurrent depth (a stack-balance approach) rather
	// than naive pair-counting because pairs like `{{ {{ x }} }}` would
	// otherwise be silently miscounted.
	//
	// Algorithm: scan once. On `{{` push a level; on `}}` pop if the
	// stack is non-empty (else ignore - malformed). The maximum depth
	// reached during the scan is the value we cap.
	maxConcurrent := 0
	stack := 0
	for i := 0; i < len(prompt)-1; {
		if prompt[i] == '{' && prompt[i+1] == '{' {
			stack++
			if stack > maxConcurrent {
				maxConcurrent = stack
			}
			i += 2
			continue
		}
		if prompt[i] == '}' && prompt[i+1] == '}' {
			if stack > 0 {
				stack--
			}
			i += 2
			continue
		}
		i++
	}
	if maxConcurrent > maxPromptPlaceholder {
		return fmt.Errorf("%w: nesting level %d > %d", ErrPromptTooDeep, maxConcurrent, maxPromptPlaceholder)
	}
	return nil
}

// DefaultPromptHash returns sha256(prompt) in hex. Test-only helper used by
// TestRenderDefaultPrompt_stableHash to assert the default prompt's bytes are
// stable across builds (otherwise fixture-based regression tests drift).
func DefaultPromptHash(prompt string) string {
	sum := sha256.Sum256([]byte(prompt))
	return hex.EncodeToString(sum[:])
}

// formatList renders a comma-separated list with a fallback default when
// the list is empty.
func formatList(values []string, fallback string) string {
	if len(values) == 0 {
		return fallback
	}
	cleaned := make([]string, 0, len(values))
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v != "" {
			cleaned = append(cleaned, v)
		}
	}
	if len(cleaned) == 0 {
		return fallback
	}
	return strings.Join(cleaned, ", ")
}

// sanitizeNameForPrompt removes ASCII control chars and trims length before
// injecting the collection name into the prompt. It does NOT trim
// Legitimate Unicode letters — the knowledge name may legitimately be
// Spanish/French/etc.
func sanitizeNameForPrompt(name string) string {
	name = strings.TrimSpace(name)
	if utf8.RuneCountInString(name) > 128 {
		// Best-effort prefix cut. We don't slice bytes directly because
		// that may cut a multi-byte rune.
		count := 0
		for i := range name {
			if count == 128 {
				name = name[:i]
				break
			}
			count++
		}
	}
	var b strings.Builder
	b.Grow(len(name))
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}
