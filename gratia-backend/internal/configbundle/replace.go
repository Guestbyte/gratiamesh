package configbundle

import (
	"fmt"
	"net/url"
	"regexp"
	"sort"
	"strings"
)

// Replacement is a literal substring substitution applied before import apply.
type Replacement struct {
	From string `json:"from" yaml:"from"`
	To   string `json:"to" yaml:"to"`
}

var (
	urlLikeRe  = regexp.MustCompile(`(?i)https?://[^\s"'\\]+`)
	hostPortRe = regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9.-]+\.[a-z]{2,}(?::\d{1,5})?\b`)
)

var remapKeyHints = map[string]struct{}{
	"host": {}, "base_url": {}, "endpoint": {}, "url": {}, "k8s_name": {},
	"hostname": {}, "server": {}, "uri": {}, "internal_base_url": {},
}

// ApplyReplacements mutates inventory string fields with literal from→to
// (longest from first). Returns count of substitutions performed.
func ApplyReplacements(inv *Inventory, reps []Replacement) int {
	if inv == nil || len(reps) == 0 {
		return 0
	}
	ordered := append([]Replacement(nil), reps...)
	sort.Slice(ordered, func(i, j int) bool {
		return len(ordered[i].From) > len(ordered[j].From)
	})
	n := 0
	replace := func(s string) string {
		out := s
		for _, r := range ordered {
			if r.From == "" || !strings.Contains(out, r.From) {
				continue
			}
			out2 := strings.ReplaceAll(out, r.From, r.To)
			if out2 != out {
				n++
				out = out2
			}
		}
		return out
	}
	replaceMap := func(m map[string]interface{}) {
		if m == nil {
			return
		}
		walkStrings(m, replace)
	}

	if inv.AppSettings != nil {
		inv.AppSettings.BrandingName = replace(inv.AppSettings.BrandingName)
		inv.AppSettings.BrandingLogoURL = replace(inv.AppSettings.BrandingLogoURL)
	}
	for i := range inv.LLMs {
		inv.LLMs[i].BaseURL = replace(inv.LLMs[i].BaseURL)
		replaceMap(inv.LLMs[i].Extra)
	}
	for i := range inv.Agents {
		a := &inv.Agents[i]
		a.SystemPrompt = replace(a.SystemPrompt)
		a.Description = replace(a.Description)
		replaceMap(a.OrchestrationConfig)
		replaceMap(a.ContextPolicy)
	}
	for i := range inv.Tools {
		replaceMap(inv.Tools[i].Config)
	}
	for i := range inv.MCPServers {
		inv.MCPServers[i].URL = replace(inv.MCPServers[i].URL)
		replaceMap(inv.MCPServers[i].Config)
	}
	for i := range inv.Sandboxes {
		replaceMap(inv.Sandboxes[i].Config)
		inv.Sandboxes[i].MCPServerName = replace(inv.Sandboxes[i].MCPServerName)
	}
	for i := range inv.Knowledge {
		k := &inv.Knowledge[i]
		k.S3Bucket = replace(k.S3Bucket)
		k.S3Prefix = replace(k.S3Prefix)
		replaceMap(k.S3InlineConfig)
		replaceMap(k.DriveInlineConfig)
		replaceMap(k.GitInlineConfig)
		replaceMap(k.WebInlineConfig)
		replaceMap(k.Microsoft365InlineConfig)
	}
	for i := range inv.Datasources {
		replaceMap(inv.Datasources[i].Config)
	}
	for i := range inv.DataProducts {
		replaceMap(inv.DataProducts[i].SourceConfig)
	}
	for i := range inv.OAuthClients {
		for j, u := range inv.OAuthClients[i].RedirectURIs {
			inv.OAuthClients[i].RedirectURIs[j] = replace(u)
		}
		for j, o := range inv.OAuthClients[i].AllowedOrigins {
			inv.OAuthClients[i].AllowedOrigins[j] = replace(o)
		}
	}
	return n
}

func walkStrings(m map[string]interface{}, replace func(string) string) {
	for k, v := range m {
		switch t := v.(type) {
		case string:
			m[k] = replace(t)
		case map[string]interface{}:
			walkStrings(t, replace)
		case []interface{}:
			for i, item := range t {
				switch u := item.(type) {
				case string:
					t[i] = replace(u)
				case map[string]interface{}:
					walkStrings(u, replace)
				}
			}
		}
	}
}

// DetectedValue is a candidate string for the remap wizard.
type DetectedValue struct {
	ResourceType string `json:"resource_type"`
	ResourceID   string `json:"resource_id"`
	Field        string `json:"field"`
	Value        string `json:"value"`
}

// DetectRemapCandidates scans inventory for URL/host-like strings.
func DetectRemapCandidates(inv Inventory) []DetectedValue {
	var out []DetectedValue
	seen := map[string]bool{}
	add := func(rtype, rid, field, val string) {
		val = strings.TrimSpace(val)
		if val == "" || len(val) < 4 {
			return
		}
		key := rtype + "|" + rid + "|" + field + "|" + val
		if seen[key] {
			return
		}
		if !looksRemappable(field, val) {
			return
		}
		seen[key] = true
		out = append(out, DetectedValue{ResourceType: rtype, ResourceID: rid, Field: field, Value: val})
	}
	collectMap := func(rtype, rid, prefix string, m map[string]interface{}) {
		collectMapStrings(m, prefix, func(field, val string) {
			add(rtype, rid, field, val)
		})
	}

	for _, m := range inv.MCPServers {
		add(string(TypeMCPServers), m.Name, "url", m.URL)
		collectMap(string(TypeMCPServers), m.Name, "config", m.Config)
	}
	for _, s := range inv.Sandboxes {
		collectMap(string(TypeSandboxes), s.Name, "config", s.Config)
	}
	for _, d := range inv.Datasources {
		collectMap(string(TypeDatasources), d.Name, "config", d.Config)
	}
	for _, k := range inv.Knowledge {
		collectMap(string(TypeKnowledge), k.Name, "s3_inline_config", k.S3InlineConfig)
		collectMap(string(TypeKnowledge), k.Name, "git_inline_config", k.GitInlineConfig)
		collectMap(string(TypeKnowledge), k.Name, "web_inline_config", k.WebInlineConfig)
		collectMap(string(TypeKnowledge), k.Name, "drive_inline_config", k.DriveInlineConfig)
		collectMap(string(TypeKnowledge), k.Name, "microsoft365_inline_config", k.Microsoft365InlineConfig)
		add(string(TypeKnowledge), k.Name, "s3_bucket", k.S3Bucket)
	}
	for _, l := range inv.LLMs {
		add(string(TypeLLMs), l.Name, "base_url", l.BaseURL)
	}
	for _, dp := range inv.DataProducts {
		collectMap(string(TypeDataProducts), dp.Name, "source_config", dp.SourceConfig)
	}
	for _, c := range inv.OAuthClients {
		for _, u := range c.RedirectURIs {
			add(string(TypeOAuthClients), c.ClientID, "redirect_uris", u)
		}
		for _, o := range c.AllowedOrigins {
			add(string(TypeOAuthClients), c.ClientID, "allowed_origins", o)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ResourceType != out[j].ResourceType {
			return out[i].ResourceType < out[j].ResourceType
		}
		return out[i].Value < out[j].Value
	})
	return out
}

func collectMapStrings(m map[string]interface{}, prefix string, fn func(field, val string)) {
	if m == nil {
		return
	}
	for k, v := range m {
		field := k
		if prefix != "" {
			field = prefix + "." + k
		}
		switch t := v.(type) {
		case string:
			fn(field, t)
		case map[string]interface{}:
			collectMapStrings(t, field, fn)
		}
	}
}

func looksRemappable(field, val string) bool {
	base := field
	if i := strings.LastIndex(field, "."); i >= 0 {
		base = field[i+1:]
	}
	if _, ok := remapKeyHints[strings.ToLower(base)]; ok {
		return true
	}
	if urlLikeRe.MatchString(val) {
		return true
	}
	if _, err := url.ParseRequestURI(val); err == nil && strings.Contains(val, "://") {
		return true
	}
	if hostPortRe.MatchString(val) && (strings.Contains(val, ".") || strings.Contains(val, ":")) {
		return true
	}
	return false
}

// ValidateReplacements returns an error if any From is empty.
func ValidateReplacements(reps []Replacement) error {
	for i, r := range reps {
		if strings.TrimSpace(r.From) == "" {
			return fmt.Errorf("configbundle: replacements[%d].from is empty", i)
		}
	}
	return nil
}
