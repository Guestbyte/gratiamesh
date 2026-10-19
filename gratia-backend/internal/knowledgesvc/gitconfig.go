package knowledgesvc

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
)

// GitRepoConfig holds HTTPS Git credentials.
type GitRepoConfig struct {
	RepoURL  string `json:"repo_url"`
	UserName string `json:"user_name"`
	UserPAT  string `json:"user_pat"`
}

// gitRepoForDisplay reads the public repo URL. The PAT may live only in the sealed blob.
func gitRepoForDisplay(raw []byte) (GitRepoConfig, bool) {
	var cfg GitRepoConfig
	if len(raw) == 0 || json.Unmarshal(raw, &cfg) != nil {
		return cfg, false
	}
	cfg.RepoURL = strings.TrimSpace(cfg.RepoURL)
	if cfg.RepoURL == "" {
		return cfg, false
	}
	return cfg, true
}

func ParseGitRepoConfig(raw []byte) (GitRepoConfig, error) {
	var cfg GitRepoConfig
	if len(raw) == 0 {
		return cfg, fmt.Errorf("empty git config")
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("invalid git config: %w", err)
	}
	return ValidateGitRepoConfig(cfg)
}

func ValidateGitRepoConfig(cfg GitRepoConfig) (GitRepoConfig, error) {
	cfg.RepoURL = strings.TrimSpace(strings.TrimSuffix(cfg.RepoURL, "/"))
	cfg.UserName = strings.TrimSpace(cfg.UserName)
	cfg.UserPAT = strings.TrimSpace(cfg.UserPAT)
	if cfg.RepoURL == "" || cfg.UserName == "" || cfg.UserPAT == "" {
		return cfg, fmt.Errorf("repo_url, user_name and user_pat are required")
	}
	return cfg, nil
}

// HTTPSCloneURL returns https://host/.../repo.git without embedded credentials.
func (c GitRepoConfig) HTTPSCloneURL() string {
	repo := strings.TrimSpace(c.RepoURL)
	repo = strings.TrimPrefix(repo, "https://")
	repo = strings.TrimPrefix(repo, "http://")
	if idx := strings.Index(repo, "@"); idx >= 0 {
		repo = repo[idx+1:]
	}
	if !strings.HasSuffix(strings.ToLower(repo), ".git") {
		repo += ".git"
	}
	return "https://" + repo
}

// RedactedRepoURL hides credentials for UI display.
func (c GitRepoConfig) RedactedRepoURL() string {
	u, err := url.Parse(c.HTTPSCloneURL())
	if err != nil {
		return c.RepoURL
	}
	return u.Host + u.Path
}
