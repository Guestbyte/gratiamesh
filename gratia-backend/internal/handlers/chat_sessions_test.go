package handlers

import "testing"

func TestSessionMetadataSource(t *testing.T) {
	tests := []struct {
		name     string
		metadata string
		want     string
	}{
		{name: "empty", metadata: "", want: ""},
		{name: "empty object", metadata: "{}", want: ""},
		{name: "widget source", metadata: `{"source":"admin-assistant-widget"}`, want: AdminAssistantSource},
		{name: "other source", metadata: `{"source":"other"}`, want: "other"},
		{name: "no source", metadata: `{"title":"hello"}`, want: ""},
		{name: "invalid json", metadata: `{invalid`, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := sessionMetadataSource([]byte(tt.metadata))
			if got != tt.want {
				t.Fatalf("sessionMetadataSource(%q) = %q, want %q", tt.metadata, got, tt.want)
			}
		})
	}
}
