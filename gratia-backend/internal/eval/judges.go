package eval

import (
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode"
)

// JudgeScore is one judge outcome for a case.
type JudgeScore struct {
	Kind     string  `json:"kind"`
	Name     string  `json:"name"`
	Score    float64 `json:"score"`
	Passed   bool    `json:"passed"`
	Reason   string  `json:"reason,omitempty"`
	Primary  bool    `json:"primary,omitempty"`
	Required bool    `json:"required,omitempty"`
	Tokens   int     `json:"tokens,omitempty"`
}

// CaseJudgement aggregates all judge scores for one case.
type CaseJudgement struct {
	Scores []JudgeScore `json:"scores"`
	Passed bool         `json:"passed"`
}

// JudgeCaseInput is the material every judge sees.
type JudgeCaseInput struct {
	Query            string
	ExpectedAnswer   string
	ExpectedBehavior string
	Response         string
	Trace            *ExecutionTrace
	ToolsExecuted    []string
	AdherenceMin     float64
}

var nonWord = regexp.MustCompile(`[^\p{L}\p{N}]+`)

// RunDeterministicJudges evaluates exact/contains/similarity (no LLM).
func RunDeterministicJudges(specs []JudgeSpec, in JudgeCaseInput) []JudgeScore {
	out := make([]JudgeScore, 0, len(specs))
	for _, spec := range specs {
		switch spec.Kind {
		case JudgeExactMatch:
			out = append(out, scoreExact(spec, in))
		case JudgeContains:
			out = append(out, scoreContains(spec, in))
		case JudgeNotContains:
			out = append(out, scoreNotContains(spec, in))
		case JudgeSimilarity:
			out = append(out, scoreSimilarity(spec, in))
		case JudgeToolCalled:
			out = append(out, scoreToolCalled(spec, in))
		case JudgeToolNotCalled:
			out = append(out, scoreToolNotCalled(spec, in))
		}
	}
	return out
}

func scoreExact(spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	exp := normalizeText(in.ExpectedAnswer)
	got := normalizeText(in.Response)
	pass := exp != "" && exp == got
	score := 0.0
	if pass {
		score = 1
	}
	reason := "exact mismatch"
	if pass {
		reason = "exact match"
	}
	if exp == "" {
		reason = "no expected_answer; skipped as fail"
	}
	return JudgeScore{
		Kind: spec.Kind, Name: nameOrKind(spec), Score: score, Passed: pass,
		Reason: reason, Primary: spec.Primary, Required: spec.Required,
	}
}

func scoreContains(spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	exp := strings.TrimSpace(in.ExpectedAnswer)
	got := strings.ToLower(in.Response)
	pass := false
	reason := "expected_answer empty"
	score := 0.0
	if exp != "" {
		needle := strings.ToLower(exp)
		pass = strings.Contains(got, needle)
		if pass {
			score = 1
			reason = "contains expected_answer"
		} else {
			reason = "response missing expected_answer"
		}
	}
	return JudgeScore{
		Kind: spec.Kind, Name: nameOrKind(spec), Score: score, Passed: pass,
		Reason: reason, Primary: spec.Primary, Required: spec.Required,
	}
}

func judgeConfigString(cfg map[string]any, key string) string {
	if cfg == nil {
		return ""
	}
	if s, ok := cfg[key].(string); ok {
		return strings.TrimSpace(s)
	}
	return ""
}

func executedToolNames(in JudgeCaseInput) ([]string, bool) {
	if len(in.ToolsExecuted) > 0 {
		return in.ToolsExecuted, true
	}
	if in.Trace != nil {
		names := make([]string, 0, len(in.Trace.ToolsExecuted))
		for _, item := range in.Trace.ToolsExecuted {
			names = append(names, item.Name)
		}
		return names, true
	}
	return nil, false
}

func joinToolsOrNone(names []string) string {
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}

func scoreToolCalled(spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	tool := judgeConfigString(spec.Config, "tool")
	if tool == "" {
		return JudgeScore{
			Kind: spec.Kind, Name: nameOrKind(spec), Score: 0, Passed: false,
			Reason: "config.tool empty", Primary: spec.Primary, Required: spec.Required,
		}
	}
	names, hasTrace := executedToolNames(in)
	if !hasTrace {
		return JudgeScore{
			Kind: spec.Kind, Name: nameOrKind(spec), Score: 0, Passed: false,
			Reason: "sin traza de tools", Primary: spec.Primary, Required: spec.Required,
		}
	}
	for _, n := range names {
		if strings.EqualFold(strings.TrimSpace(n), tool) {
			return JudgeScore{
				Kind: spec.Kind, Name: nameOrKind(spec), Score: 1, Passed: true,
				Reason: fmt.Sprintf("tool %q called", tool), Primary: spec.Primary, Required: spec.Required,
			}
		}
	}
	return JudgeScore{
		Kind: spec.Kind, Name: nameOrKind(spec), Score: 0, Passed: false,
		Reason: fmt.Sprintf("tool %q not called (executed: %s)", tool, joinToolsOrNone(names)),
		Primary: spec.Primary, Required: spec.Required,
	}
}

func scoreToolNotCalled(spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	tool := judgeConfigString(spec.Config, "tool")
	if tool == "" {
		return JudgeScore{
			Kind: spec.Kind, Name: nameOrKind(spec), Score: 0, Passed: false,
			Reason: "config.tool empty", Primary: spec.Primary, Required: spec.Required,
		}
	}
	names, hasTrace := executedToolNames(in)
	if !hasTrace {
		return JudgeScore{
			Kind: spec.Kind, Name: nameOrKind(spec), Score: 1, Passed: true,
			Reason: "sin traza de tools (no llamada)", Primary: spec.Primary, Required: spec.Required,
		}
	}
	for _, n := range names {
		if strings.EqualFold(strings.TrimSpace(n), tool) {
			return JudgeScore{
				Kind: spec.Kind, Name: nameOrKind(spec), Score: 0, Passed: false,
				Reason: fmt.Sprintf("forbidden tool %q was called (executed: %s)", tool, joinToolsOrNone(names)),
				Primary: spec.Primary, Required: spec.Required,
			}
		}
	}
	return JudgeScore{
		Kind: spec.Kind, Name: nameOrKind(spec), Score: 1, Passed: true,
		Reason: fmt.Sprintf("tool %q not called", tool), Primary: spec.Primary, Required: spec.Required,
	}
}

func scoreNotContains(spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	needle := judgeConfigString(spec.Config, "text")
	if needle == "" {
		needle = strings.TrimSpace(in.ExpectedAnswer)
	}
	if needle == "" {
		return JudgeScore{
			Kind: spec.Kind, Name: nameOrKind(spec), Score: 0, Passed: false,
			Reason: "no config.text or expected_answer", Primary: spec.Primary, Required: spec.Required,
		}
	}
	got := strings.ToLower(in.Response)
	if strings.Contains(got, strings.ToLower(needle)) {
		return JudgeScore{
			Kind: spec.Kind, Name: nameOrKind(spec), Score: 0, Passed: false,
			Reason: fmt.Sprintf("response contains forbidden text %q", needle),
			Primary: spec.Primary, Required: spec.Required,
		}
	}
	return JudgeScore{
		Kind: spec.Kind, Name: nameOrKind(spec), Score: 1, Passed: true,
		Reason: "response does not contain forbidden text", Primary: spec.Primary, Required: spec.Required,
	}
}

func scoreSimilarity(spec JudgeSpec, in JudgeCaseInput) JudgeScore {
	exp := in.ExpectedAnswer
	if exp == "" {
		return JudgeScore{
			Kind: spec.Kind, Name: nameOrKind(spec), Score: 0, Passed: false,
			Reason: "no expected_answer for similarity", Primary: spec.Primary, Required: spec.Required,
		}
	}
	sim := lexicalSimilarity(exp, in.Response)
	// Pass threshold 0.5 for lexical Jaccard/Dice blend.
	pass := sim >= 0.5
	return JudgeScore{
		Kind: spec.Kind, Name: nameOrKind(spec), Score: round3(sim), Passed: pass,
		Reason: "lexical similarity", Primary: spec.Primary, Required: spec.Required,
	}
}

// AggregateCasePass applies primary + required judges (grill §9.10).
func AggregateCasePass(scores []JudgeScore, adherenceMin float64) CaseJudgement {
	if adherenceMin <= 0 {
		adherenceMin = DefaultAdherenceMin
	}
	passed := true
	hasGate := false
	for _, s := range scores {
		gate := s.Primary || s.Required
		if !gate {
			continue
		}
		hasGate = true
		ok := s.Passed
		if IsLLMJudgeKind(s.Kind) {
			ok = s.Score >= adherenceMin
			// Reflect pass on primary adherence using threshold.
			s.Passed = ok
		}
		if !ok {
			passed = false
		}
	}
	if !hasGate {
		// Fallback: all scores must pass if none marked primary/required.
		for _, s := range scores {
			if !s.Passed {
				passed = false
				break
			}
		}
	}
	// Rewrite LLM judge Passed in slice for persistence.
	out := make([]JudgeScore, len(scores))
	copy(out, scores)
	for i := range out {
		if IsLLMJudgeKind(out[i].Kind) && (out[i].Primary || out[i].Required) {
			out[i].Passed = out[i].Score >= adherenceMin
		}
	}
	return CaseJudgement{Scores: out, Passed: passed}
}

func nameOrKind(spec JudgeSpec) string {
	if spec.Name != "" {
		return spec.Name
	}
	return spec.Kind
}

func normalizeText(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	s = nonWord.ReplaceAllString(s, " ")
	return strings.Join(strings.Fields(s), " ")
}

func lexicalSimilarity(a, b string) float64 {
	ta := tokenSet(a)
	tb := tokenSet(b)
	if len(ta) == 0 && len(tb) == 0 {
		return 1
	}
	if len(ta) == 0 || len(tb) == 0 {
		return 0
	}
	inter := 0
	for t := range ta {
		if _, ok := tb[t]; ok {
			inter++
		}
	}
	// Dice coefficient: 2|A∩B| / (|A|+|B|)
	return 2 * float64(inter) / float64(len(ta)+len(tb))
}

func tokenSet(s string) map[string]struct{} {
	s = strings.ToLower(s)
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	})
	out := make(map[string]struct{}, len(fields))
	for _, f := range fields {
		if f == "" {
			continue
		}
		out[f] = struct{}{}
	}
	return out
}

// Round3 rounds to 3 decimal places for summary/compare JSON.
func Round3(v float64) float64 {
	return math.Round(v*1000) / 1000
}

func round3(v float64) float64 { return Round3(v) }

// MarshalJudgeScores encodes scores JSONB.
func MarshalJudgeScores(scores []JudgeScore) ([]byte, error) {
	return json.Marshal(scores)
}
