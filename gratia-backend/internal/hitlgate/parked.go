package hitlgate

import (
	"encoding/json"
	"errors"

	"github.com/cloudwego/eino/schema"
	"github.com/google/uuid"
)

// ParkedError signals the graph stopped because one or more tool calls wait
// for operator approval. ResumeState is persisted on agent_runs.hitl_resume.
type ParkedError struct {
	RunID       uuid.UUID
	ResumeState ResumeState
}

func (e *ParkedError) Error() string {
	if e == nil {
		return ErrParked.Error()
	}
	return ErrParked.Error()
}

func (e *ParkedError) Unwrap() error { return ErrParked }

// IsParked reports whether err is (or wraps) a durable park.
func IsParked(err error) bool {
	return errors.Is(err, ErrParked)
}

// AsParked extracts *ParkedError when present.
func AsParked(err error) (*ParkedError, bool) {
	var p *ParkedError
	if errors.As(err, &p) {
		return p, true
	}
	return nil, false
}

// ResumeState is JSON-serialized onto agent_runs.hitl_resume.
type ResumeState struct {
	SessionID    string            `json:"session_id"`
	History      []json.RawMessage `json:"history"`       // messages before assistant tool round
	Assistant    json.RawMessage   `json:"assistant"`     // assistant message with tool_calls
	EarlyResults []json.RawMessage `json:"early_results"` // tool msgs already executed
}

// EncodeMessages marshals eino messages for hitl_resume.
func EncodeMessages(msgs []*schema.Message) ([]json.RawMessage, error) {
	out := make([]json.RawMessage, 0, len(msgs))
	for _, m := range msgs {
		if m == nil {
			continue
		}
		b, err := json.Marshal(m)
		if err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, nil
}

// DecodeMessages unmarshals hitl_resume message blobs.
func DecodeMessages(raw []json.RawMessage) ([]*schema.Message, error) {
	out := make([]*schema.Message, 0, len(raw))
	for _, b := range raw {
		var m schema.Message
		if err := json.Unmarshal(b, &m); err != nil {
			return nil, err
		}
		cp := m
		out = append(out, &cp)
	}
	return out, nil
}

// DecisionResult is the synthetic tool payload for reject/expire (and optional approve note).
type DecisionResult struct {
	Status string `json:"status"`
	Reason string `json:"reason,omitempty"`
}

// MarshalDecision builds the tool result JSON for rejected/expired (and approve notes).
func MarshalDecision(status, reason string) string {
	b, _ := json.Marshal(DecisionResult{Status: status, Reason: reason})
	return string(b)
}
