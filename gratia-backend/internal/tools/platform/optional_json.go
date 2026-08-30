package platform

import (
	"bytes"
	"encoding/json"
)

// optionalJSON distinguishes omitted JSON fields from explicit null (clear/inherit).
type optionalJSON struct {
	Set bool
	Raw json.RawMessage
}

func (o *optionalJSON) UnmarshalJSON(b []byte) error {
	o.Set = true
	if bytes.Equal(bytes.TrimSpace(b), []byte("null")) {
		o.Raw = nil
		return nil
	}
	o.Raw = append(json.RawMessage(nil), b...)
	return nil
}
