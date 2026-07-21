package datasources

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"gratia/internal/ssrf"
)

type gitConfig struct {
	RepoURL  string `json:"repo_url"`
	UserName string `json:"user_name"`
	UserPAT  string `json:"user_pat"`
}

func probeGit(configJSON []byte) ProbeResult {
	var cfg gitConfig
	if err := json.Unmarshal(configJSON, &cfg); err != nil {
		return ProbeResult{OK: false, Message: "invalid config: " + err.Error()}
	}
	repoURL := strings.TrimSpace(strings.TrimSuffix(cfg.RepoURL, "/"))
	userName := strings.TrimSpace(cfg.UserName)
	userPAT := strings.TrimSpace(cfg.UserPAT)
	if repoURL == "" || userName == "" || userPAT == "" {
		return ProbeResult{OK: false, Message: "repo_url, user_name and user_pat are required"}
	}
	httpURL := "https://" + strings.TrimPrefix(strings.TrimPrefix(repoURL, "https://"), "http://")
	if !strings.HasSuffix(strings.ToLower(httpURL), ".git") {
		httpURL += ".git"
	}
	if err := ssrf.AssertSafeHTTPURL(httpURL); err != nil {
		return ProbeResult{OK: false, Message: "unsafe repo_url: " + err.Error()}
	}
	client := ssrf.SafeHTTPClient(20 * time.Second)
	req, err := http.NewRequest(http.MethodGet, httpURL, nil)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	req.SetBasicAuth(userName, userPAT)
	resp, err := client.Do(req)
	if err != nil {
		return ProbeResult{OK: false, Message: err.Error()}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return ProbeResult{OK: false, Message: fmt.Sprintf("HTTP %d from Git host", resp.StatusCode)}
	}
	return ProbeResult{OK: true, Message: "connected"}
}
