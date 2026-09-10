package handlers

import (
	"bytes"
	"encoding/json"
)

// OptionalQuota distinguishes omitted JSON fields from explicit null (inherit).
type OptionalQuota struct {
	Set bool
	Raw json.RawMessage
}

func (o OptionalQuota) MarshalJSON() ([]byte, error) {
	if !o.Set || len(o.Raw) == 0 {
		return []byte("null"), nil
	}
	return o.Raw, nil
}

func (o *OptionalQuota) UnmarshalJSON(b []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Raw = nil
		return nil
	}
	o.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// OptionalRunBudget distinguishes omitted run_budget from explicit null (clear).
type OptionalRunBudget struct {
	Set bool
	Raw json.RawMessage
}

func (o OptionalRunBudget) MarshalJSON() ([]byte, error) {
	if !o.Set || len(o.Raw) == 0 {
		return []byte("null"), nil
	}
	return o.Raw, nil
}

func (o *OptionalRunBudget) UnmarshalJSON(b []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Raw = nil
		return nil
	}
	o.Raw = append(json.RawMessage(nil), b...)
	return nil
}

// OptionalBool distinguishes omitted boolean from explicit false/true.
type OptionalBool struct {
	Set   bool
	Value bool
}

func (o OptionalBool) MarshalJSON() ([]byte, error) {
	if !o.Set {
		return []byte("null"), nil
	}
	return json.Marshal(o.Value)
}

func (o *OptionalBool) UnmarshalJSON(b []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Value = false
		return nil
	}
	return json.Unmarshal(b, &o.Value)
}
