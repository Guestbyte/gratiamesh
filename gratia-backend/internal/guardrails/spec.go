// Package guardrails evaluates FinOps and policy rules before LLM/agent work.
package guardrails

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Period kinds for token quotas.
const (
	PeriodHour        = "hour"
	PeriodDay         = "day"
	PeriodWeek        = "week"
	PeriodMonth       = "month"
	PeriodRollingDays = "rolling_days"
)

// Subject identifies which quota fired.
const (
	SubjectUser  = "user"
	SubjectAgent = "agent"
	SubjectLLM   = "llm"
)

// Spec is the JSON shape stored in users/agents/llms.token_quota and
// app_settings.default_*_token_quota.
type Spec struct {
	LimitTokens int64  `json:"limit_tokens"`
	Period      string `json:"period"`
	PeriodDays  int    `json:"period_days,omitempty"`
	Timezone    string `json:"timezone,omitempty"`
}

// Decision is the result of evaluating one or more quotas.
type Decision struct {
	Allow    bool
	Subject  string
	Message  string
	Used     int64
	Reserved int64 // estimated input tokens reserved for this request (pre-check)
	Limit    int64
	Period   string
	ResetsAt *time.Time
}

// ParseSpec decodes JSONB. Empty/null bytes → (nil, nil) meaning inherit/absent.
func ParseSpec(raw []byte) (*Spec, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, nil
	}
	var s Spec
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("parse token_quota: %w", err)
	}
	s.Period = strings.TrimSpace(strings.ToLower(s.Period))
	s.Timezone = strings.TrimSpace(s.Timezone)
	return &s, nil
}

// NormalizeSpec validates and clamps a custom quota. limit_tokens <= 0 means
// explicit unlimited (caller should store {"limit_tokens":0}).
func NormalizeSpec(s *Spec, defaultTZ string) (*Spec, error) {
	if s == nil {
		return nil, nil
	}
	if s.LimitTokens <= 0 {
		return &Spec{LimitTokens: 0}, nil
	}
	period := strings.TrimSpace(strings.ToLower(s.Period))
	if period == "" {
		period = PeriodDay
	}
	switch period {
	case PeriodHour, PeriodDay, PeriodWeek, PeriodMonth:
		tz := strings.TrimSpace(s.Timezone)
		if tz == "" {
			tz = defaultTZ
		}
		if tz == "" {
			tz = "UTC"
		}
		if _, err := time.LoadLocation(tz); err != nil {
			return nil, fmt.Errorf("invalid timezone %q", tz)
		}
		return &Spec{LimitTokens: s.LimitTokens, Period: period, Timezone: tz}, nil
	case PeriodRollingDays:
		days := s.PeriodDays
		if days < 1 {
			days = 1
		}
		if days > 366 {
			days = 366
		}
		return &Spec{LimitTokens: s.LimitTokens, Period: period, PeriodDays: days}, nil
	default:
		return nil, fmt.Errorf("invalid period %q", period)
	}
}

// SpecToJSON returns JSONB bytes, or nil for SQL NULL (inherit).
func SpecToJSON(s *Spec) ([]byte, error) {
	if s == nil {
		return nil, nil
	}
	return json.Marshal(s)
}

// ResolveEffective picks entity override over default. nil result = no limit.
// Entity NULL → use default. Entity limit_tokens<=0 → unlimited. Else entity.
func ResolveEffective(entityRaw, defaultRaw []byte, fallbackTZ string) (*Spec, error) {
	entity, err := ParseSpec(entityRaw)
	if err != nil {
		return nil, err
	}
	def, err := ParseSpec(defaultRaw)
	if err != nil {
		return nil, err
	}

	var chosen *Spec
	if entity == nil {
		chosen = def
	} else {
		chosen = entity
	}
	if chosen == nil || chosen.LimitTokens <= 0 {
		return nil, nil
	}
	return NormalizeSpec(chosen, fallbackTZ)
}

// WindowStart returns the inclusive start of the quota window for now.
func WindowStart(spec *Spec, now time.Time) (time.Time, *time.Time, error) {
	if spec == nil {
		return time.Time{}, nil, fmt.Errorf("nil spec")
	}
	switch spec.Period {
	case PeriodRollingDays:
		days := spec.PeriodDays
		if days < 1 {
			days = 1
		}
		start := now.Add(-time.Duration(days) * 24 * time.Hour)
		return start, nil, nil
	case PeriodHour, PeriodDay, PeriodWeek, PeriodMonth:
		tz := spec.Timezone
		if tz == "" {
			tz = "UTC"
		}
		loc, err := time.LoadLocation(tz)
		if err != nil {
			return time.Time{}, nil, fmt.Errorf("timezone: %w", err)
		}
		local := now.In(loc)
		var startLocal time.Time
		switch spec.Period {
		case PeriodHour:
			startLocal = time.Date(local.Year(), local.Month(), local.Day(), local.Hour(), 0, 0, 0, loc)
		case PeriodDay:
			startLocal = time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, loc)
		case PeriodWeek:
			// ISO week: Monday = start
			weekday := int(local.Weekday())
			if weekday == 0 {
				weekday = 7
			}
			monday := local.AddDate(0, 0, -(weekday - 1))
			startLocal = time.Date(monday.Year(), monday.Month(), monday.Day(), 0, 0, 0, 0, loc)
		case PeriodMonth:
			startLocal = time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc)
		}
		var reset time.Time
		switch spec.Period {
		case PeriodHour:
			reset = startLocal.Add(time.Hour)
		case PeriodDay:
			reset = startLocal.AddDate(0, 0, 1)
		case PeriodWeek:
			reset = startLocal.AddDate(0, 0, 7)
		case PeriodMonth:
			reset = startLocal.AddDate(0, 1, 0)
		}
		return startLocal.UTC(), &reset, nil
	default:
		return time.Time{}, nil, fmt.Errorf("invalid period %q", spec.Period)
	}
}

// Check compares used+reserved tokens against the effective limit.
// reserved is a pre-call estimate of this request's input tokens (0 = none).
// Output tokens are not estimated; a single call can still overshoot after allow.
func Check(subject string, spec *Spec, used, reserved int64, now time.Time) (Decision, error) {
	if spec == nil || spec.LimitTokens <= 0 {
		return Decision{Allow: true}, nil
	}
	if reserved < 0 {
		reserved = 0
	}
	_, resetsAt, err := WindowStart(spec, now)
	if err != nil {
		return Decision{}, err
	}
	projected := used + reserved
	if projected >= spec.LimitTokens {
		var msg string
		if reserved > 0 {
			msg = fmt.Sprintf(
				"Token quota exceeded for %s (%d used + %d estimated input / %d, period=%s).",
				subject, used, reserved, spec.LimitTokens, spec.Period,
			)
		} else {
			msg = fmt.Sprintf("Token quota exceeded for %s (%d / %d, period=%s).", subject, used, spec.LimitTokens, spec.Period)
		}
		if resetsAt != nil {
			msg = fmt.Sprintf("%s Resets at %s.", msg, resetsAt.Format(time.RFC3339))
		}
		return Decision{
			Allow:    false,
			Subject:  subject,
			Message:  msg,
			Used:     used,
			Reserved: reserved,
			Limit:    spec.LimitTokens,
			Period:   spec.Period,
			ResetsAt: resetsAt,
		}, nil
	}
	return Decision{
		Allow:    true,
		Subject:  subject,
		Used:     used,
		Reserved: reserved,
		Limit:    spec.LimitTokens,
		Period:   spec.Period,
		ResetsAt: resetsAt,
	}, nil
}
