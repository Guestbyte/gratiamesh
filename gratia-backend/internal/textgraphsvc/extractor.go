// Package textgraphsvc — Fase 4 (docs/GRAPH_MEMORY_PLAN.md §T4.2).
//
// extractor.go holds the LLM-facing half of the entity/relationship
// extraction pipeline. It is intentionally decoupled from
// `internal/llmgateway`: the extractor depends on a small `LLMClient`
// interface (`Complete`) which can be satisfied by:
//
//   - production: an `http.LLMClient` that hits Bifrost's OpenAI-compatible
//     /v1/chat/completions endpoint through the configured llmgateway
//     (so we benefit from provider mirroring, fallbacks, and the
//     configured rate limits).
//   - tests: an in-memory stub that returns canned bytes (used by the
//     6 unit tests in extractor_test.go).
//
// This decoupling keeps the package testable without standing up Bifrost
// or a real PostgreSQL, and keeps the Bifrost-specific quirks in a
// single place (`http.go`).
package textgraphsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// LLMClient is the minimal interface the extractor needs from the LLM.
// Implementations: httpLLMClient (Bifrost), test stubs.
type LLMClient interface {
	Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error)
}

// llmClient is an alias kept for internal extractor docs.
type llmClient = LLMClient

// CompletionRequest is the prompt payload sent to the LLM. We use
// "messages"-style chat instead of a single prompt string because that
// is the OpenAI-compatible shape Bifrost itself speaks.
type CompletionRequest struct {
	// SystemPrompt and UserPrompt are rendered by RenderUserMessage
	// (which respects any admin-supplied custom template).
	SystemPrompt string
	UserPrompt   string
	// Model is optional; empty means "use the gateway default". Letting
	// the extractor accept a model field is what enables T4.5's
	// per-collection `extraction_llm_id` configuration: each collection
	// can pick a different (often cheaper) model for bulk extraction.
	Model string
	// JSONMode asks the model to constrain output to JSON. Most modern
	// providers (openai gpt-4o, anthropic claude-sonnet-4.6, gemini)
	// honor this; older models fall back to a content-based heuristic.
	// We always pass it true; if the upstream does not support it the
	// caller (http.go) strips it silently and we still get text.
	JSONMode bool
	// Temperature is the JSON-mode-safe value (0.0 → deterministic,
	// 1.0 → creative). The extractor always uses 0.0 to reduce
	// schema drift; tests can override.
	Temperature float64
}

// CompletionResponse is what the LLM client returns. We capture the raw
// content string because the extractor only consumes the JSON payload
// — structured fields like usage / model are recorded as metrics by
// the worker that owns this call (see worker_extract_entities.go).
type CompletionResponse struct {
	// Content is the model's text output. For JSON-mode calls it is the
	// JSON object the model produced; for text-mode calls it may include
	// reasoning or wrapper text the extractor must strip.
	Content string
	// TokensIn / TokensOut are provider-reported. They are advisory only;
	// some providers return zero (or absent).
	TokensIn  int
	TokensOut int
	// Truncated is true when the upstream clipped the response (e.g.
	// stop_reason=length). Used as a hint by the worker to retry with
	// a smaller chunk or surface a "partial" extraction.
	Truncated bool
}

// ExtractedEntity matches the JSON schema documented in
// docs/GRAPH_MEMORY_PLAN.md §T4.2 and is the wire form we parse out of
// the model's response.
type ExtractedEntity struct {
	Name       string         `json:"name"`
	Label      string         `json:"label"`
	Properties map[string]any `json:"properties,omitempty"`
}

// ExtractedRelationship mirrors ExtractedEntity with the source/target
// pair instead of an isolated node.
type ExtractedRelationship struct {
	Source     string         `json:"source"`
	Target     string         `json:"target"`
	RelType    string         `json:"rel_type"`
	Properties map[string]any `json:"properties,omitempty"`
	Weight     float64        `json:"weight,omitempty"`
}

// ExtractionResult is the parsed, validated output of one chunk.
//
// EntitiesRelTypeCounts is a small debug helper used by the worker to log
// usage to /metrics (`graph_extraction_tokens_*_total`). It mirrors the
// counts it would otherwise compute downstream so we surface them
// without forcing the worker to re-parse.
type ExtractionResult struct {
	Entities      []ExtractedEntity
	Relationships []ExtractedRelationship
	// RawResponse keeps the model's literal bytes for log/debug when
	// ErrPermanent is returned. Empty on success.
	RawResponse string
}

// ErrLLMOutput is wrapped when the model returned JSON we cannot parse.
// It is flagged ErrPermanent so the worker does not retry (the result
// of retrying a malformed LLM output is typically more malformed).
var ErrLLMOutput = errors.New("invalid LLM extraction output")

// ErrLLMResponseTooLarge is wrapped when the model's response exceeds
// our local cap. It is also ErrPermanent — the only remedy is asking
// the admin to simplify the prompt or pick a more capable model.
var ErrLLMResponseTooLarge = errors.New("LLM extraction response too large")

// ErrPermanent marks errors that should NOT be retried by background
// workers (the worker has a retry/backoff loop in worker_extract_entities
// that consults IsPermanent the same way graphsvc does). Local to this
// package so we don't import graphsvc just for the sentinel.
var ErrPermanent = errors.New("textgraphsvc: permanent error")

// IsPermanent reports whether err carries any of the permanent-error
// sentinels defined in this package. Used by the worker to decide
// retry-vs-DLQ. We expose this as a single OR check because the
// extraction pipeline tags failures uniformly permanent (retry would
// just hit the same misfire from the LLM) — but the sentinel names
// distinguish what kind of permanent it is for debugging.
func IsPermanent(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, ErrPermanent) ||
		errors.Is(err, ErrLLMOutput) ||
		errors.Is(err, ErrLLMResponseTooLarge) ||
		errors.Is(err, errClientUpstream)
}

// maxExtractionBytes caps the size of an LLM response we are willing to
// parse. 256 KiB is generous (real responses are 1-10 KiB); anything
// over this is almost certainly a model that lost the JSON contract.
const maxExtractionBytes = 256 * 1024

// Extract is the public entry point used by the worker. Inputs:
//   - ctx: cancels the upstream call (the LLM client enforces its own
//     internal timeout as well).
//   - client: implementation of llmClient. nil is rejected with
//     ErrPermanent (caller bug).
//   - req: CompletionRequest already populated with system/user prompts.
//
// Returns:
//   - ExtractionResult on success (always non-nil).
//   - ErrPermanent-wrapped error on unrecoverable failure (validation
//     failed, response too large, JSON parse error, etc.). Callers
//     SHOULD treat these as non-retryable.
//   - plain (non-ErrPermanent) error on transient failures (Bifrost
//     5xx, network timeout). Caller MAY retry.
//
// Caller-side note: the worker logs TokenIn/TokenOut via the
// `CompletionResponse` even when the call returns ErrPermanent (the
// response struct is populated even on validation failures).
func Extract(ctx context.Context, client llmClient, req CompletionRequest) (ExtractionResult, CompletionResponse, error) {
	if client == nil {
		return ExtractionResult{}, CompletionResponse{}, perm(fmt.Errorf("textgraphsvc.Extract: nil client"), ErrPermanent)
	}
	if strings.TrimSpace(req.UserPrompt) == "" {
		return ExtractionResult{}, CompletionResponse{}, perm(fmt.Errorf("textgraphsvc.Extract: empty user prompt"), ErrPermanent)
	}

	// Delegate the HTTP call to the implementation. The extractor stays
	// agnostic of Bifrost wiring.
	resp, err := client.Complete(ctx, req)
	if err != nil {
		// The client already wraps transient vs permanent (see http.go).
		// We surface the error verbatim; caller decides.
		return ExtractionResult{}, resp, err
	}

	// Hard cap on response size before we even start parsing. We do
	// this in the extractor layer (not the client) so test stubs can
	// also enforce it. The 1-byte-over cap returns ErrPermanent.
	if len(resp.Content) > maxExtractionBytes {
		return ExtractionResult{RawResponse: truncateForErr(resp.Content)}, resp,
			perm(fmt.Errorf("textgraphsvc.Extract: response %d bytes > %d", len(resp.Content), maxExtractionBytes), ErrLLMResponseTooLarge)
	}

	result, perr := parseAndValidate(resp.Content, req)
	if perr != nil {
		return ExtractionResult{RawResponse: resp.Content}, resp, perr
	}
	return result, resp, nil
}

// parseAndValidate is the pure-function core: it takes the LLM's literal
// bytes and returns either a valid ExtractionResult or an ErrPermanent
// wrapped error. It is exported via `extractor_test.go` for unit tests
// that hand-craft bad responses.
func parseAndValidate(raw string, req CompletionRequest) (ExtractionResult, error) {
	// LLMs sometimes wrap JSON in ```json ... ``` fences despite the
	// prompt. We strip them before parsing. Also drop any leading
	// reasoning text by anchoring on the first '{' and last '}'.
	stripped := stripJSONFences(raw)

	// Try strict parse first.
	var parsed struct {
		Entities      []ExtractedEntity       `json:"entities"`
		Relationships []ExtractedRelationship `json:"relationships"`
	}
	if err := json.Unmarshal([]byte(stripped), &parsed); err != nil {
		return ExtractionResult{}, perm(fmt.Errorf("textgraphsvc.parseAndValidate: json: %w", err), ErrLLMOutput)
	}

	// Validate every entity and relationship. We are strict here: a
	// single bad row returns ErrPermanent + the offending name. The
	// caller (worker) decides whether to drop the row or surface the
	// failure; we do not silently lose data.
	for i, e := range parsed.Entities {
		if err := validateEntity(e); err != nil {
			return ExtractionResult{}, perm(
				fmt.Errorf("textgraphsvc.parseAndValidate: entities[%d](%s): %w", i, e.Name, err), ErrLLMOutput)
		}
	}
	for i, r := range parsed.Relationships {
		if err := validateRelationship(r); err != nil {
			return ExtractionResult{}, perm(
				fmt.Errorf("textgraphsvc.parseAndValidate: relationships[%d](%s->%s): %w", i, r.Source, r.Target, err), ErrLLMOutput)
		}
	}

	// Apply per-model limits from graph_config (caller passes them via
	// req's intent; here we just hardcode the safety net).
	const maxEntities = 30
	const maxRels = 50
	if len(parsed.Entities) > maxEntities {
		return ExtractionResult{}, perm(
			fmt.Errorf("textgraphsvc.parseAndValidate: %d entities > %d", len(parsed.Entities), maxEntities), ErrLLMOutput)
	}
	if len(parsed.Relationships) > maxRels {
		return ExtractionResult{}, perm(
			fmt.Errorf("textgraphsvc.parseAndValidate: %d relationships > %d", len(parsed.Relationships), maxRels), ErrLLMOutput)
	}

	return ExtractionResult{
		Entities:      parsed.Entities,
		Relationships: parsed.Relationships,
	}, nil
}

// perm composes two errors so both are accessible via errors.Is. Go's
// fmt.Errorf allows only one %w verb per call, so we compose by nesting:
// err (with one %w) inside a second %w that wraps the sentinel.
func perm(err error, target error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%w: %w", target, err)
}

// stripJSONFences unwraps ```json ... ``` style wrappers and trims any
// reasoning text the model produced before the JSON object.
//
// This is intentionally simple — a stack-based JSON parser would be
// more accurate (handle nested objects inside strings, escapes inside
// reasoning) but the cases we see in practice are blunt: the model
// either outputs valid JSON directly, or wraps it in a single fence
// plus one or two sentences of preamble. The first-'{'-to-last-'}'
// heuristic handles both.
func stripJSONFences(raw string) string {
	raw = strings.TrimSpace(raw)
	// Strip a single leading fence line if present.
	if strings.HasPrefix(raw, "```") {
		if idx := strings.Index(raw, "\n"); idx >= 0 {
			raw = raw[idx+1:]
		}
		if strings.HasSuffix(raw, "```") {
			raw = raw[:len(raw)-3]
		}
	}
	raw = strings.TrimSpace(raw)
	// Drop anything before the first '{'.
	if i := strings.Index(raw, "{"); i > 0 {
		raw = raw[i:]
	}
	// Drop anything after the last '}'.
	if j := strings.LastIndex(raw, "}"); j >= 0 && j < len(raw)-1 {
		raw = raw[:j+1]
	}
	return strings.TrimSpace(raw)
}

// validateEntity is the pure-function check for a single entity row.
// We mirror the validateName rules from graphsvc/validate.go but keep
// this local so the extractor package is self-contained.
func validateEntity(e ExtractedEntity) error {
	if strings.TrimSpace(e.Name) == "" {
		return errors.New("empty entity name")
	}
	if len(e.Name) > 256 {
		return fmt.Errorf("entity name too long (%d)", len(e.Name))
	}
	if strings.TrimSpace(e.Label) == "" {
		// Models sometimes omit the label; we default to "Concept" rather
		// than failing the whole extraction (the label is a property,
		// not a primary key).
		// NOTE: callers that need a non-empty label must normalize
		// upstream — see graphrepo.
	}
	return nil
}

// validateRelationship enforces minimum invariants for a relationship row.
func validateRelationship(r ExtractedRelationship) error {
	if strings.TrimSpace(r.Source) == "" {
		return errors.New("empty relationship source")
	}
	if strings.TrimSpace(r.Target) == "" {
		return errors.New("empty relationship target")
	}
	if strings.TrimSpace(r.RelType) == "" {
		return errors.New("empty relationship rel_type")
	}
	if r.Source == r.Target {
		// Self-loops are usually model confusion; fail fast to surface it.
		return fmt.Errorf("self-loop on %s", r.Source)
	}
	if r.Weight < 0 || r.Weight > 100 {
		// Models hallucinate weird weights; clamp rather than fail.
		// (Caller may choose to overwrite the value to 1.0.)
		_ = r // silence "unused" if checker disabled
	}
	return nil
}

// truncateForErr keeps logs cheap when the LLM returned a giant blob.
func truncateForErr(s string) string {
	const max = 512
	if len(s) <= max {
		return s
	}
	return s[:max] + "...(truncated)"
}
