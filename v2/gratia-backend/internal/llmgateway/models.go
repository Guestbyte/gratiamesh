package llmgateway

import "time"

type Model struct {
	ID      string `json:"id"`
	Object  string `json:"object"`
	Created int64  `json:"created"`
	OwnedBy string `json:"owned_by"`
}

type ProviderSpec struct {
	Name    string                 `json:"name"`
	Kind    string                 `json:"kind"`
	Config  map[string]interface{} `json:"config"`
	Enabled bool                   `json:"enabled"`
}

type ChatRequest struct {
	Model    string                 `json:"model"`
	Messages []ChatMessage          `json:"messages"`
	Stream   bool                   `json:"stream"`
	Config   map[string]interface{} `json:"config,omitempty"`
}

type ChatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type UsageReport struct {
	TotalRequests int64     `json:"total_requests"`
	TotalTokens   int64     `json:"total_tokens"`
	Period        time.Time `json:"period"`
}

type ProviderStatus struct {
	Name     string    `json:"name"`
	Kind     string    `json:"kind"`
	Enabled  bool      `json:"enabled"`
	Healthy  bool      `json:"healthy"`
	LastSync time.Time `json:"last_sync"`
}
