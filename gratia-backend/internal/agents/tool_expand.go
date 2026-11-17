package agents

import (
	"encoding/json"
	"strings"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/schema"
	"github.com/eino-contrib/jsonschema"
)

// Discover tool names recognized for mid-run Tool RAG expand.
const (
	DiscoverToolsName     = "gm_discover_tools"
	DiscoverToolsAlias    = "discover_tools"
	// Headroom above a fat tool_core (~28) + top_k so discover/recovery can still inject.
	DefaultMaxActiveTools = 48
)

// IsDiscoverToolName reports whether a tool call triggers mid-run expand.
func IsDiscoverToolName(name string) bool {
	n := strings.TrimSpace(name)
	return n == DiscoverToolsName || n == DiscoverToolsAlias
}

// ParseDiscoverInjectableNames extracts tool names from a discover tool JSON result.
// Prefer "injectable" / "tools[].name"; ignore core-only always-present names optionally.
func ParseDiscoverInjectableNames(result string) []string {
	result = strings.TrimSpace(result)
	if result == "" {
		return nil
	}
	var payload struct {
		InjectedNow bool `json:"injected_now"`
		Injectable  []struct {
			Name string `json:"name"`
		} `json:"injectable"`
		Tools []struct {
			Name string `json:"name"`
		} `json:"tools"`
	}
	if err := json.Unmarshal([]byte(result), &payload); err != nil {
		return nil
	}
	src := payload.Injectable
	if len(src) == 0 {
		src = payload.Tools
	}
	out := make([]string, 0, len(src))
	seen := map[string]struct{}{}
	for _, t := range src {
		n := strings.TrimSpace(t.Name)
		if n == "" {
			continue
		}
		if IsDiscoverToolName(n) {
			continue
		}
		if _, ok := seen[n]; ok {
			continue
		}
		seen[n] = struct{}{}
		out = append(out, n)
	}
	return out
}

// ExpandTools merges named tools from catalog into active. Returns count newly added.
// Caps total active tools at maxActive (default DefaultMaxActiveTools) and adds at most
// maxAdd new tools (0 → min(8, remaining capacity)).
func ExpandTools(active *[]Tool, catalog []Tool, names []string, maxActive, maxAdd int) int {
	if active == nil || len(catalog) == 0 || len(names) == 0 {
		return 0
	}
	if maxActive <= 0 {
		maxActive = DefaultMaxActiveTools
	}
	if maxAdd <= 0 {
		maxAdd = 8
	}
	have := map[string]struct{}{}
	for _, t := range *active {
		have[t.Name] = struct{}{}
	}
	byName := map[string]Tool{}
	for _, t := range catalog {
		byName[t.Name] = t
	}
	added := 0
	for _, name := range names {
		if added >= maxAdd {
			break
		}
		if len(*active) >= maxActive {
			break
		}
		if _, ok := have[name]; ok {
			continue
		}
		t, ok := byName[name]
		if !ok {
			continue
		}
		*active = append(*active, t)
		have[name] = struct{}{}
		added++
	}
	return added
}

// RebindChatModelTools rebuilds the tool schema list on a ToolCallingChatModel.
func RebindChatModelTools(m model.ToolCallingChatModel, tools []Tool) (model.ToolCallingChatModel, error) {
	if m == nil || len(tools) == 0 {
		return m, nil
	}
	infos := make([]*schema.ToolInfo, 0, len(tools))
	for _, t := range tools {
		params, err := toolParamsOneOf(t.Parameters)
		if err != nil {
			params = schema.NewParamsOneOfByParams(map[string]*schema.ParameterInfo{
				"query": {
					Type:     schema.String,
					Desc:     "Arguments for the tool",
					Required: false,
				},
			})
		}
		infos = append(infos, &schema.ToolInfo{
			Name:        t.Name,
			Desc:        t.Description,
			ParamsOneOf: params,
		})
	}
	return m.WithTools(infos)
}

func toolParamsOneOf(params map[string]interface{}) (*schema.ParamsOneOf, error) {
	if len(params) == 0 {
		return nil, errEmptyParams
	}
	raw, err := json.Marshal(params)
	if err != nil {
		return nil, err
	}
	var s jsonschema.Schema
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, err
	}
	return schema.NewParamsOneOfByJSONSchema(&s), nil
}

type emptyParamsError struct{}

func (emptyParamsError) Error() string { return "empty parameters" }

var errEmptyParams = emptyParamsError{}
