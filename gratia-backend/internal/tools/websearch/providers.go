package websearch

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func providerFor(name string) (Provider, error) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case ProviderTavily:
		return tavilyProvider{}, nil
	case ProviderBrave:
		return braveProvider{}, nil
	case ProviderSerper:
		return serperProvider{}, nil
	default:
		return nil, fmt.Errorf("unknown web_search provider %q", name)
	}
}

type tavilyProvider struct{}

func (tavilyProvider) Name() string { return ProviderTavily }

func (tavilyProvider) Search(ctx context.Context, req SearchRequest) (Response, error) {
	body, _ := json.Marshal(map[string]any{
		"api_key":        req.APIKey,
		"query":          req.Query,
		"max_results":    req.MaxResults,
		"include_answer": true,
	})
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.tavily.com/search", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	raw, err := doJSON(httpReq, req.TimeoutMS)
	if err != nil {
		return Response{}, err
	}
	var parsed struct {
		Answer  string `json:"answer"`
		Results []struct {
			Title   string  `json:"title"`
			URL     string  `json:"url"`
			Content string  `json:"content"`
			Score   float64 `json:"score"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Response{}, fmt.Errorf("tavily decode: %w", err)
	}
	out := Response{Query: req.Query, Provider: ProviderTavily, Answer: strings.TrimSpace(parsed.Answer)}
	for _, r := range parsed.Results {
		out.Results = append(out.Results, Result{
			Title: r.Title, URL: r.URL, Snippet: r.Content, Score: r.Score,
		})
	}
	return out, nil
}

type braveProvider struct{}

func (braveProvider) Name() string { return ProviderBrave }

func (braveProvider) Search(ctx context.Context, req SearchRequest) (Response, error) {
	u, _ := url.Parse("https://api.search.brave.com/res/v1/web/search")
	q := u.Query()
	q.Set("q", req.Query)
	q.Set("count", strconv.Itoa(req.MaxResults))
	u.RawQuery = q.Encode()
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("X-Subscription-Token", req.APIKey)
	raw, err := doJSON(httpReq, req.TimeoutMS)
	if err != nil {
		return Response{}, err
	}
	var parsed struct {
		Web struct {
			Results []struct {
				Title       string `json:"title"`
				URL         string `json:"url"`
				Description string `json:"description"`
				Age         string `json:"age"`
			} `json:"results"`
		} `json:"web"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Response{}, fmt.Errorf("brave decode: %w", err)
	}
	out := Response{Query: req.Query, Provider: ProviderBrave}
	for i, r := range parsed.Web.Results {
		out.Results = append(out.Results, Result{
			Title: r.Title, URL: r.URL, Snippet: r.Description,
			Score: 1.0 - float64(i)*0.01, PublishedAt: r.Age,
		})
	}
	return out, nil
}

type serperProvider struct{}

func (serperProvider) Name() string { return ProviderSerper }

func (serperProvider) Search(ctx context.Context, req SearchRequest) (Response, error) {
	body, _ := json.Marshal(map[string]any{"q": req.Query, "num": req.MaxResults})
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://google.serper.dev/search", bytes.NewReader(body))
	if err != nil {
		return Response{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("X-API-KEY", req.APIKey)
	raw, err := doJSON(httpReq, req.TimeoutMS)
	if err != nil {
		return Response{}, err
	}
	var parsed struct {
		Organic []struct {
			Title   string `json:"title"`
			Link    string `json:"link"`
			Snippet string `json:"snippet"`
			Date    string `json:"date"`
		} `json:"organic"`
		AnswerBox struct {
			Answer  string `json:"answer"`
			Snippet string `json:"snippet"`
		} `json:"answerBox"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return Response{}, fmt.Errorf("serper decode: %w", err)
	}
	answer := strings.TrimSpace(parsed.AnswerBox.Answer)
	if answer == "" {
		answer = strings.TrimSpace(parsed.AnswerBox.Snippet)
	}
	out := Response{Query: req.Query, Provider: ProviderSerper, Answer: answer}
	for i, r := range parsed.Organic {
		out.Results = append(out.Results, Result{
			Title: r.Title, URL: r.Link, Snippet: r.Snippet,
			Score: 1.0 - float64(i)*0.01, PublishedAt: r.Date,
		})
	}
	return out, nil
}

func doJSON(req *http.Request, timeoutMS int) ([]byte, error) {
	if timeoutMS <= 0 {
		timeoutMS = DefaultTimeoutMS
	}
	client := &http.Client{Timeout: time.Duration(timeoutMS) * time.Millisecond}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(body))
		if len(msg) > 200 {
			msg = msg[:200] + "…"
		}
		return nil, fmt.Errorf("provider HTTP %d: %s", resp.StatusCode, msg)
	}
	return body, nil
}
