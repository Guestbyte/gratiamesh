// Package runstep is the live execution timeline for an agent run.
// Labels are platform copy in the language of the user message, not model text.
package runstep

import (
	"context"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

const maxSteps = 80
const maxDetail = 140

// KindProgress identifies a conversational or friendly user-facing progress update.
const KindProgress = "progress"

// Step is one orchestration event (tool, delegation, approval).
type Step struct {
	Seq     int    `json:"seq"`
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Status  string `json:"status"`
	Tool    string `json:"tool,omitempty"`
	Agent   string `json:"agent,omitempty"`
	Label   string `json:"label"`
	Detail  string `json:"detail,omitempty"`
	Style   string `json:"style,omitempty"`
	Display string `json:"-"`
}

type emitter struct {
	locale string
	emit   func(Step)
	mu     sync.Mutex
	seq    int
	sent   int
}

type ctxKey struct{}

// Bind attaches a step emitter. Later Emit calls fill seq, label, and detail.
func Bind(ctx context.Context, locale string, emit func(Step)) context.Context {
	if emit == nil {
		return ctx
	}
	return context.WithValue(ctx, ctxKey{}, &emitter{
		locale: Normalize(locale),
		emit:   emit,
	})
}

// Locale returns the normalized locale ("en" or "es") of the bound emitter.
func Locale(ctx context.Context) string {
	em, _ := ctx.Value(ctxKey{}).(*emitter)
	if em == nil {
		return "en"
	}
	return em.locale
}

// Emit delivers one step when an emitter is bound. Extra steps past the cap are dropped.
func Emit(ctx context.Context, step Step) {
	em, _ := ctx.Value(ctxKey{}).(*emitter)
	if em == nil || em.emit == nil {
		return
	}
	em.mu.Lock()
	defer em.mu.Unlock()
	// Keep room for terminal guardrail explanations after a long tool loop.
	if em.sent >= maxSteps && !(step.Kind == "guardrail_stop" && em.sent < maxSteps+2) {
		return
	}
	em.seq++
	em.sent++
	step.Seq = em.seq
	if step.ID == "" && step.Kind == "guardrail_stop" {
		step.ID = "guardrail:" + strconv.Itoa(em.seq)
	}
	step.Detail = sanitizeDetail(step.Detail)
	if strings.TrimSpace(step.Label) == "" {
		step.Label = Label(em.locale, step)
	}
	em.emit(step)
}

func sanitizeDetail(s string) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if s == "" {
		return ""
	}
	if utf8.RuneCountInString(s) <= maxDetail {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxDetail]) + "…"
}

// Compact keeps the latest event for each id, in first-seen order.
func Compact(steps []Step) []Step {
	if len(steps) == 0 {
		return nil
	}
	order := make([]string, 0, len(steps))
	last := make(map[string]Step, len(steps))
	for _, s := range steps {
		key := strings.TrimSpace(s.ID)
		if key == "" {
			key = strings.TrimSpace(s.Label)
		}
		if _, ok := last[key]; !ok {
			order = append(order, key)
		}
		last[key] = s
	}
	out := make([]Step, 0, len(order))
	for _, k := range order {
		out = append(out, last[k])
	}
	return out
}

// Meta converts compacted steps into JSON-ready maps for chat metadata.
func Meta(steps []Step) []map[string]any {
	steps = Compact(steps)
	if len(steps) == 0 {
		return nil
	}
	out := make([]map[string]any, 0, len(steps))
	for _, s := range steps {
		m := map[string]any{
			"seq":    s.Seq,
			"id":     s.ID,
			"kind":   s.Kind,
			"status": s.Status,
			"label":  s.Label,
		}
		if s.Tool != "" {
			m["tool"] = s.Tool
		}
		if s.Agent != "" {
			m["agent"] = s.Agent
		}
		if s.Detail != "" {
			m["detail"] = s.Detail
		}
		if s.Style != "" {
			m["style"] = s.Style
		}
		out = append(out, m)
	}
	return out
}

// Prettify turns a tool identifier into a short display name.
func Prettify(name string) string {
	name = strings.TrimSpace(name)
	name = strings.ReplaceAll(name, "_", " ")
	return strings.Join(strings.Fields(name), " ")
}
