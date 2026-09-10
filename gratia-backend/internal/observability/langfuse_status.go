package observability

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// LangfuseStatus describes whether Langfuse tracing is configured and reachable.
type LangfuseStatus struct {
	Connected bool   `json:"connected"`
	Project   string `json:"project,omitempty"`
	BaseURL   string `json:"base_url,omitempty"`
}

// LangfuseConfigured reports whether Langfuse export env vars are set.
func LangfuseConfigured() bool {
	if strings.EqualFold(os.Getenv("LANGFUSE_ENABLED"), "false") {
		return false
	}
	if langfuseOTLPConfigFromEnv() != nil {
		return true
	}
	return otlpTracesEndpointFromEnv() != ""
}

// CheckLangfuse verifies credentials against the Langfuse public API.
func CheckLangfuse(ctx context.Context) *LangfuseStatus {
	if !LangfuseConfigured() {
		return nil
	}

	pub := strings.TrimSpace(os.Getenv("LANGFUSE_PUBLIC_KEY"))
	sec := strings.TrimSpace(os.Getenv("LANGFUSE_SECRET_KEY"))
	base := strings.TrimRight(strings.TrimSpace(os.Getenv("LANGFUSE_BASE_URL")), "/")
	if pub == "" || sec == "" || base == "" {
		// OTEL-only config without LANGFUSE_* — treat as configured but skip UI probe.
		endpoint := strings.TrimSpace(os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT"))
		if endpoint != "" {
			return &LangfuseStatus{Connected: true, BaseURL: endpoint}
		}
		return nil
	}

	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/api/public/projects", nil)
	if err != nil {
		return nil
	}
	auth := base64.StdEncoding.EncodeToString([]byte(pub + ":" + sec))
	req.Header.Set("Authorization", "Basic "+auth)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil
	}

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	project := parseLangfuseProjectName(body)

	return &LangfuseStatus{
		Connected: true,
		Project:   project,
		BaseURL:   base,
	}
}

func parseLangfuseProjectName(body []byte) string {
	var parsed struct {
		Data []struct {
			Name string `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil || len(parsed.Data) == 0 {
		return ""
	}
	return parsed.Data[0].Name
}
