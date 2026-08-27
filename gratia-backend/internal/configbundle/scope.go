package configbundle

import (
	"fmt"
	"strings"
)

// NormalizeScope resolves include/exclude into the effective set of resource types.
// Empty include+exclude is an error (must be explicit).
func NormalizeScope(s Scope) ([]ResourceType, error) {
	if len(s.Include) == 0 && len(s.Exclude) == 0 {
		return nil, fmt.Errorf("configbundle: scope must set include and/or exclude")
	}
	want := map[ResourceType]bool{}
	if len(s.Include) == 0 {
		for _, t := range AllResourceTypes {
			want[t] = true
		}
	} else {
		for _, t := range s.Include {
			if !isKnownType(t) {
				return nil, fmt.Errorf("configbundle: unknown resource type %q", t)
			}
			want[t] = true
		}
	}
	for _, t := range s.Exclude {
		if !isKnownType(t) {
			return nil, fmt.Errorf("configbundle: unknown resource type %q", t)
		}
		delete(want, t)
	}
	out := make([]ResourceType, 0, len(want))
	for _, t := range AllResourceTypes {
		if want[t] {
			out = append(out, t)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("configbundle: scope resolves to empty resource set")
	}
	return out, nil
}

func isKnownType(t ResourceType) bool {
	for _, k := range AllResourceTypes {
		if k == t {
			return true
		}
	}
	return false
}

func typeEnabled(types []ResourceType, t ResourceType) bool {
	for _, x := range types {
		if x == t {
			return true
		}
	}
	return false
}

// filterAllows returns true if filters do not restrict this type, or id is listed.
func filterAllows(s Scope, typeKey string, id string) bool {
	ids, ok := s.Filters[typeKey]
	if !ok || len(ids) == 0 {
		return true
	}
	id = strings.TrimSpace(id)
	for _, want := range ids {
		if strings.TrimSpace(want) == id {
			return true
		}
	}
	return false
}

// Selection is the resolved set of logical IDs to export after filters + deps.
type Selection struct {
	Types          []ResourceType
	AppSettings    bool
	LLMs           map[string]bool
	Agents         map[string]bool
	Tools          map[string]bool
	ToolGroups     map[string]bool
	MCPServers     map[string]bool
	Sandboxes      map[string]bool
	Knowledge      map[string]bool
	Datasources    map[string]bool
	DataRetrievers map[string]bool
	DataAgents     map[string]bool
}

func newSelection(types []ResourceType) Selection {
	return Selection{
		Types:          types,
		LLMs:           map[string]bool{},
		Agents:         map[string]bool{},
		Tools:          map[string]bool{},
		ToolGroups:     map[string]bool{},
		MCPServers:     map[string]bool{},
		Sandboxes:      map[string]bool{},
		Knowledge:      map[string]bool{},
		Datasources:    map[string]bool{},
		DataRetrievers: map[string]bool{},
		DataAgents:     map[string]bool{},
	}
}

// Inventory is the full in-memory catalog used for scope resolution (pre-DB or post-load).
type Inventory struct {
	AppSettings    *AppSettingsDef
	LLMs           []LLMDef
	Agents         []AgentDef
	Tools          []ToolDef
	ToolGroups     []ToolGroupDef
	MCPServers     []MCPServerDef
	Sandboxes      []SandboxDef
	Knowledge      []KnowledgeDef
	Datasources    []DatasourceDef
	DataRetrievers []DataRetrieverDef
	DataAgents     []DataAgentDef
}

// ResolveSelection applies scope filters and optional dependency expansion.
func ResolveSelection(inv Inventory, scope Scope) (Selection, error) {
	types, err := NormalizeScope(scope)
	if err != nil {
		return Selection{}, err
	}
	sel := newSelection(types)

	if typeEnabled(types, TypeAppSettings) && inv.AppSettings != nil {
		sel.AppSettings = true
	}

	if typeEnabled(types, TypeLLMs) {
		for _, l := range inv.LLMs {
			if filterAllows(scope, string(TypeLLMs), l.Name) {
				sel.LLMs[l.Name] = true
			}
		}
	}
	if typeEnabled(types, TypeAgents) {
		for _, a := range inv.Agents {
			if filterAllows(scope, string(TypeAgents), a.Indicator) {
				sel.Agents[a.Indicator] = true
			}
		}
	}
	if typeEnabled(types, TypeTools) {
		for _, t := range inv.Tools {
			if !scope.IncludeSystemPlatform && strings.HasPrefix(t.Name, "gm_") {
				continue
			}
			if filterAllows(scope, string(TypeTools), t.Name) {
				sel.Tools[t.Name] = true
			}
		}
	}
	if typeEnabled(types, TypeToolGroups) {
		for _, g := range inv.ToolGroups {
			if !scope.IncludeSystemPlatform && g.IsSystem {
				continue
			}
			if filterAllows(scope, string(TypeToolGroups), g.Slug) ||
				filterAllows(scope, string(TypeToolGroups), g.Name) {
				sel.ToolGroups[g.Slug] = true
			}
		}
	}
	if typeEnabled(types, TypeMCPServers) {
		for _, m := range inv.MCPServers {
			if filterAllows(scope, string(TypeMCPServers), m.Name) {
				sel.MCPServers[m.Name] = true
			}
		}
	}
	if typeEnabled(types, TypeSandboxes) {
		for _, s := range inv.Sandboxes {
			if filterAllows(scope, string(TypeSandboxes), s.Name) {
				sel.Sandboxes[s.Name] = true
			}
		}
	}
	if typeEnabled(types, TypeKnowledge) {
		for _, k := range inv.Knowledge {
			if filterAllows(scope, string(TypeKnowledge), k.Slug) ||
				filterAllows(scope, string(TypeKnowledge), k.Name) {
				sel.Knowledge[k.Name] = true
			}
		}
	}
	if typeEnabled(types, TypeDatasources) {
		for _, d := range inv.Datasources {
			if filterAllows(scope, string(TypeDatasources), d.Slug) ||
				filterAllows(scope, string(TypeDatasources), d.Name) {
				sel.Datasources[d.Name] = true
			}
		}
	}
	if typeEnabled(types, TypeDataRetrievers) {
		for _, r := range inv.DataRetrievers {
			if filterAllows(scope, string(TypeDataRetrievers), r.Name) {
				sel.DataRetrievers[r.Name] = true
			}
		}
	}
	if typeEnabled(types, TypeDataAgents) {
		for _, d := range inv.DataAgents {
			if filterAllows(scope, string(TypeDataAgents), d.Indicator) {
				sel.DataAgents[d.Indicator] = true
			}
		}
	}

	if scope.IncludeDependencies {
		expandDependencies(inv, &sel)
	}
	return sel, nil
}

func expandDependencies(inv Inventory, sel *Selection) {
	agentByInd := map[string]AgentDef{}
	for _, a := range inv.Agents {
		agentByInd[a.Indicator] = a
	}
	sandboxByName := map[string]SandboxDef{}
	for _, s := range inv.Sandboxes {
		sandboxByName[s.Name] = s
	}
	toolByName := map[string]ToolDef{}
	for _, t := range inv.Tools {
		toolByName[t.Name] = t
	}
	knowByName := map[string]KnowledgeDef{}
	for _, k := range inv.Knowledge {
		knowByName[k.Name] = k
	}
	retrByName := map[string]DataRetrieverDef{}
	for _, r := range inv.DataRetrievers {
		retrByName[r.Name] = r
	}
	daByInd := map[string]DataAgentDef{}
	for _, d := range inv.DataAgents {
		daByInd[d.Indicator] = d
	}

	for ind := range sel.Agents {
		a := agentByInd[ind]
		if a.LLMName != "" {
			sel.LLMs[a.LLMName] = true
		}
		for _, k := range a.Knowledge {
			sel.Knowledge[k] = true
		}
		for _, t := range a.Tools {
			sel.Tools[t] = true
		}
		for _, g := range a.ToolGroups {
			sel.ToolGroups[g] = true
		}
	}
	for name := range sel.Sandboxes {
		s := sandboxByName[name]
		if s.MCPServerName != "" {
			sel.MCPServers[s.MCPServerName] = true
		}
	}
	for name := range sel.Tools {
		t := toolByName[name]
		if t.Group != "" {
			sel.ToolGroups[t.Group] = true
		}
	}
	for name := range sel.Knowledge {
		k := knowByName[name]
		if k.EmbeddingLLM != "" {
			sel.LLMs[k.EmbeddingLLM] = true
		}
		if k.DatasourceName != "" {
			sel.Datasources[k.DatasourceName] = true
		}
	}
	for name := range sel.DataRetrievers {
		r := retrByName[name]
		if r.Datasource != "" {
			sel.Datasources[r.Datasource] = true
		}
		if r.Knowledge != "" {
			sel.Knowledge[r.Knowledge] = true
		}
	}
	for ind := range sel.DataAgents {
		d := daByInd[ind]
		if d.LLMName != "" {
			sel.LLMs[d.LLMName] = true
		}
	}
}

// ApplySelection filters inventory to the selection.
func ApplySelection(inv Inventory, sel Selection) Inventory {
	out := Inventory{}
	if sel.AppSettings {
		out.AppSettings = inv.AppSettings
	}
	for _, l := range inv.LLMs {
		if sel.LLMs[l.Name] {
			out.LLMs = append(out.LLMs, l)
		}
	}
	for _, a := range inv.Agents {
		if sel.Agents[a.Indicator] {
			out.Agents = append(out.Agents, a)
		}
	}
	for _, t := range inv.Tools {
		if sel.Tools[t.Name] {
			out.Tools = append(out.Tools, t)
		}
	}
	for _, g := range inv.ToolGroups {
		if sel.ToolGroups[g.Slug] {
			out.ToolGroups = append(out.ToolGroups, g)
		}
	}
	for _, m := range inv.MCPServers {
		if sel.MCPServers[m.Name] {
			out.MCPServers = append(out.MCPServers, m)
		}
	}
	for _, s := range inv.Sandboxes {
		if sel.Sandboxes[s.Name] {
			out.Sandboxes = append(out.Sandboxes, s)
		}
	}
	for _, k := range inv.Knowledge {
		if sel.Knowledge[k.Name] {
			out.Knowledge = append(out.Knowledge, k)
		}
	}
	for _, d := range inv.Datasources {
		if sel.Datasources[d.Name] {
			out.Datasources = append(out.Datasources, d)
		}
	}
	for _, r := range inv.DataRetrievers {
		if sel.DataRetrievers[r.Name] {
			out.DataRetrievers = append(out.DataRetrievers, r)
		}
	}
	for _, d := range inv.DataAgents {
		if sel.DataAgents[d.Indicator] {
			out.DataAgents = append(out.DataAgents, d)
		}
	}
	return out
}
