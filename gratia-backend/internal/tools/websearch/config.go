package websearch

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"

	"gratia/internal/cryptoenvelope"
	"gratia/internal/vaultresolve"

	"github.com/google/uuid"
)

const (
	ProviderTavily = "tavily"
	ProviderBrave  = "brave"
	ProviderSerper = "serper"

	DefaultDailyCap   = 100
	DefaultMaxResults = 5
	DefaultTimeoutMS  = 15000
	MaxSnippetRunes   = 800
)

// Config is stored in gratia.tools.config for tool_type=web_search.
type Config struct {
	Provider     string   `json:"provider"`
	APIKeyEnc      string `json:"api_key_enc,omitempty"`      // base64 of sealed blob (legacy)
	VaultSecretID  string `json:"vault_secret_id,omitempty"` // UUID; when set, Vault is sole source
	DailyCap     int      `json:"daily_cap"`
	MaxResults   int      `json:"max_results"`
	TimeoutMS    int      `json:"timeout_ms"`
	AllowDomains []string `json:"allow_domains,omitempty"`
	DenyDomains  []string `json:"deny_domains,omitempty"`
}

// PublicConfig is safe to return in API responses.
type PublicConfig struct {
	Provider     string   `json:"provider"`
	HasAPIKey    bool     `json:"has_api_key"`
	DailyCap     int      `json:"daily_cap"`
	MaxResults   int      `json:"max_results"`
	TimeoutMS    int      `json:"timeout_ms"`
	AllowDomains []string `json:"allow_domains,omitempty"`
	DenyDomains  []string `json:"deny_domains,omitempty"`
	UsedToday    int      `json:"used_today,omitempty"`
}

func ParseConfig(raw []byte) (Config, error) {
	var cfg Config
	if len(raw) == 0 || string(raw) == "null" {
		return cfg, fmt.Errorf("web_search config required")
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return cfg, fmt.Errorf("web_search config: %w", err)
	}
	cfg.normalize()
	return cfg, cfg.Validate(false)
}

func (c *Config) normalize() {
	c.Provider = strings.ToLower(strings.TrimSpace(c.Provider))
	if c.DailyCap <= 0 {
		c.DailyCap = DefaultDailyCap
	}
	if c.MaxResults <= 0 {
		c.MaxResults = DefaultMaxResults
	}
	if c.MaxResults > 20 {
		c.MaxResults = 20
	}
	if c.TimeoutMS <= 0 {
		c.TimeoutMS = DefaultTimeoutMS
	}
	if c.TimeoutMS > 60000 {
		c.TimeoutMS = 60000
	}
	c.AllowDomains = normalizeDomains(c.AllowDomains)
	c.DenyDomains = normalizeDomains(c.DenyDomains)
}

// Validate checks provider and optional key presence.
func (c Config) Validate(requireKey bool) error {
	switch c.Provider {
	case ProviderTavily, ProviderBrave, ProviderSerper:
	default:
		return fmt.Errorf("web_search provider must be tavily|brave|serper")
	}
	if requireKey && strings.TrimSpace(c.APIKeyEnc) == "" && strings.TrimSpace(c.VaultSecretID) == "" {
		return fmt.Errorf("web_search api_key is required")
	}
	return nil
}

func (c Config) Public(usedToday int) PublicConfig {
	return PublicConfig{
		Provider:     c.Provider,
		HasAPIKey:    strings.TrimSpace(c.APIKeyEnc) != "" || strings.TrimSpace(c.VaultSecretID) != "",
		DailyCap:     c.DailyCap,
		MaxResults:   c.MaxResults,
		TimeoutMS:    c.TimeoutMS,
		AllowDomains: c.AllowDomains,
		DenyDomains:  c.DenyDomains,
		UsedToday:    usedToday,
	}
}

func (c Config) OpenAPIKey(ctx context.Context) (string, error) {
	if id := strings.TrimSpace(c.VaultSecretID); id != "" {
		uid, err := uuid.Parse(id)
		if err != nil {
			return "", fmt.Errorf("vault_secret_id: %w", err)
		}
		plain, _, err := vaultresolve.OpenRef(ctx, vaultresolve.Pool(), uuid.NullUUID{UUID: uid, Valid: true})
		if err != nil {
			return "", err
		}
		return strings.TrimSpace(plain), nil
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSpace(c.APIKeyEnc))
	if err != nil {
		return "", fmt.Errorf("decode api_key_enc: %w", err)
	}
	if len(raw) == 0 {
		return "", fmt.Errorf("web_search api key missing")
	}
	plain, err := cryptoenvelope.Decrypt(raw)
	if err != nil {
		return "", fmt.Errorf("unseal api key: %w", err)
	}
	return strings.TrimSpace(plain), nil
}

// SealAPIKey encrypts plaintext into Config.APIKeyEnc.
func SealAPIKey(plain string) (string, error) {
	plain = strings.TrimSpace(plain)
	if plain == "" {
		return "", nil
	}
	enc, err := cryptoenvelope.Encrypt(plain)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(enc), nil
}

// PrepareStore merges request config with existing, sealing a new api_key if provided.
// Request may include plaintext "api_key"; it is never persisted.
func PrepareStore(raw json.RawMessage, existing []byte) ([]byte, error) {
	var req map[string]any
	if len(raw) == 0 || string(raw) == "null" {
		req = map[string]any{}
	} else if err := json.Unmarshal(raw, &req); err != nil {
		return nil, fmt.Errorf("invalid config JSON: %w", err)
	}
	var prev Config
	if len(existing) > 0 {
		prev, _ = ParseConfig(existing)
	}
	cfg := prev
	if p, ok := req["provider"].(string); ok && strings.TrimSpace(p) != "" {
		cfg.Provider = p
	}
	if v, ok := asInt(req["daily_cap"]); ok {
		cfg.DailyCap = v
	}
	if v, ok := asInt(req["max_results"]); ok {
		cfg.MaxResults = v
	}
	if v, ok := asInt(req["timeout_ms"]); ok {
		cfg.TimeoutMS = v
	}
	if arr, ok := asStringSlice(req["allow_domains"]); ok {
		cfg.AllowDomains = arr
	}
	if arr, ok := asStringSlice(req["deny_domains"]); ok {
		cfg.DenyDomains = arr
	}
	if vid, ok := req["vault_secret_id"].(string); ok {
		vid = strings.TrimSpace(vid)
		if vid == "" {
			cfg.VaultSecretID = ""
		} else if _, err := uuid.Parse(vid); err != nil {
			return nil, fmt.Errorf("vault_secret_id: %w", err)
		} else {
			cfg.VaultSecretID = vid
			cfg.APIKeyEnc = "" // ref-first: drop legacy copy on cutover
		}
	}
	if key, ok := req["api_key"].(string); ok && strings.TrimSpace(key) != "" {
		if cfg.VaultSecretID != "" {
			return nil, fmt.Errorf("provide either vault_secret_id or api_key, not both")
		}
		sealed, err := SealAPIKey(key)
		if err != nil {
			return nil, err
		}
		cfg.APIKeyEnc = sealed
	}
	cfg.normalize()
	if err := cfg.Validate(true); err != nil {
		return nil, err
	}
	return json.Marshal(cfg)
}

func asInt(v any) (int, bool) {
	switch n := v.(type) {
	case float64:
		return int(n), true
	case int:
		return n, true
	case json.Number:
		i, err := n.Int64()
		return int(i), err == nil
	default:
		return 0, false
	}
}

func asStringSlice(v any) ([]string, bool) {
	arr, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]string, 0, len(arr))
	for _, item := range arr {
		s, ok := item.(string)
		if !ok {
			continue
		}
		out = append(out, s)
	}
	return out, true
}

func normalizeDomains(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(in))
	for _, d := range in {
		d = strings.ToLower(strings.TrimSpace(d))
		d = strings.TrimPrefix(d, "https://")
		d = strings.TrimPrefix(d, "http://")
		d = strings.TrimPrefix(d, "www.")
		if i := strings.IndexByte(d, '/'); i >= 0 {
			d = d[:i]
		}
		if d == "" {
			continue
		}
		if _, ok := seen[d]; ok {
			continue
		}
		seen[d] = struct{}{}
		out = append(out, d)
	}
	return out
}
