package handlers

import "encoding/json"

// sessionMetadataBool reads a boolean key from session metadata JSON.
func sessionMetadataBool(metadata []byte, key string) bool {
	if len(metadata) == 0 {
		return false
	}
	var m map[string]interface{}
	if err := json.Unmarshal(metadata, &m); err != nil {
		return false
	}
	v, ok := m[key]
	if !ok {
		return false
	}
	switch b := v.(type) {
	case bool:
		return b
	default:
		return false
	}
}

// mergeSessionMetadataBool sets or clears a boolean key in metadata JSON.
func mergeSessionMetadataBool(metadata []byte, key string, value bool) []byte {
	m := map[string]interface{}{}
	if len(metadata) > 0 {
		_ = json.Unmarshal(metadata, &m)
	}
	m[key] = value
	out, err := json.Marshal(m)
	if err != nil {
		return metadata
	}
	return out
}
