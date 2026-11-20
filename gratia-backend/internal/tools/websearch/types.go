package websearch

import "context"

// Result is one normalized hit returned to the model / citations UI.
type Result struct {
	Title       string  `json:"title"`
	URL         string  `json:"url"`
	Snippet     string  `json:"snippet"`
	Score       float64 `json:"score,omitempty"`
	PublishedAt string  `json:"published_at,omitempty"`
}

// Response is the stable tool output across providers.
type Response struct {
	Query    string   `json:"query"`
	Provider string   `json:"provider"`
	Answer   string   `json:"answer,omitempty"`
	Results  []Result `json:"results"`
}

// SearchRequest is passed to a Provider.
type SearchRequest struct {
	Query      string
	MaxResults int
	APIKey     string
	TimeoutMS  int
}

// Provider calls one search backend.
type Provider interface {
	Name() string
	Search(ctx context.Context, req SearchRequest) (Response, error)
}
