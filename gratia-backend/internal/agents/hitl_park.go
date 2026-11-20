package agents

import (
	"errors"

	"github.com/cloudwego/eino/schema"
)

// ErrToolParked is returned by ApproveTool when the call was parked for HITL.
var ErrToolParked = errors.New("tool call parked for HITL")

// ToolParkedError is returned from Invoke when a tool round parked one or more calls.
type ToolParkedError struct {
	BaseHistory  []*schema.Message
	Assistant    *schema.Message
	EarlyResults []*schema.Message
}

func (e *ToolParkedError) Error() string { return ErrToolParked.Error() }
func (e *ToolParkedError) Unwrap() error { return ErrToolParked }

// AsToolParked extracts *ToolParkedError when present.
func AsToolParked(err error) (*ToolParkedError, bool) {
	var p *ToolParkedError
	if errors.As(err, &p) {
		return p, true
	}
	return nil, false
}
