package cmd

import (
	"fmt"
	"strings"
)

// resourceSpec maps CLI resource names to REST collection paths.
type resourceSpec struct {
	Aliases    []string
	ListPath   string
	ListKeys   []string // JSON array wrapper keys
	NameKeys   []string
	CreatePath string // default = ListPath
	IDPath     string // printf with %s = id; default ListPath+"/%s"
	UpdateVerb string // PUT default
}

var resourceCatalog = []resourceSpec{
	{Aliases: []string{"agents", "agent"}, ListPath: "/api/v1/agents", ListKeys: []string{"items", "agents", "data"}, NameKeys: []string{"indicator", "name"}},
	{Aliases: []string{"llms", "llm"}, ListPath: "/api/v1/llm", ListKeys: []string{"items", "llms", "data"}, NameKeys: []string{"name"}},
	{Aliases: []string{"llm-providers", "llm-provider", "llmproviders"}, ListPath: "/api/v1/llm/providers", ListKeys: []string{"items", "providers", "data"}, NameKeys: []string{"name"}},
	{Aliases: []string{"knowledge", "knowledges", "kb"}, ListPath: "/api/v1/knowledge", ListKeys: []string{"items", "data"}, NameKeys: []string{"name"}},
	{Aliases: []string{"datasources", "datasource", "connections", "connection"}, ListPath: "/api/v1/datasources", ListKeys: []string{"items", "datasources", "data"}, NameKeys: []string{"name", "slug"}},
	{Aliases: []string{"data-retrievers", "data-retriever", "retrievers", "sql-ingest"}, ListPath: "/api/v1/data-retrievers", ListKeys: []string{"items", "data_retrievers", "data"}, NameKeys: []string{"name"}},
	{Aliases: []string{"tools", "tool"}, ListPath: "/api/v1/tools", ListKeys: []string{"items", "tools", "data"}, NameKeys: []string{"name"}},
	{Aliases: []string{"mcp", "mcp-servers", "mcpserver"}, ListPath: "/api/v1/mcp/servers", ListKeys: []string{"items", "servers", "data"}, NameKeys: []string{"name"}},
	{Aliases: []string{"sandboxes", "sandbox"}, ListPath: "/api/v1/sandboxes", ListKeys: []string{"items", "sandboxes", "data"}, NameKeys: []string{"name"}},
	{Aliases: []string{"users", "user"}, ListPath: "/api/v1/users", ListKeys: []string{"items", "users", "data"}, NameKeys: []string{"email", "name"}},
	{Aliases: []string{"glossary", "glossaries"}, ListPath: "/api/v1/knowledge/catalog/glossary?status=all", CreatePath: "/api/v1/knowledge/catalog/glossary", IDPath: "/api/v1/knowledge/catalog/glossary/%s", ListKeys: []string{"items", "glossary", "data"}, NameKeys: []string{"term"}, UpdateVerb: "PATCH"},
}

func lookupResource(name string) (resourceSpec, error) {
	n := strings.ToLower(strings.TrimSpace(name))
	for _, r := range resourceCatalog {
		for _, a := range r.Aliases {
			if a == n {
				return r, nil
			}
		}
	}
	return resourceSpec{}, fmt.Errorf("unknown resource %q (try: agents llms llm-providers knowledge datasources|connections data-retrievers|sql-ingest tools mcp sandboxes users glossary)", name)
}

func (r resourceSpec) createPath() string {
	if r.CreatePath != "" {
		return r.CreatePath
	}
	return r.ListPath
}

func (r resourceSpec) idPath(id string) string {
	if r.IDPath != "" {
		return fmt.Sprintf(r.IDPath, id)
	}
	return r.ListPath + "/" + id
}

func (r resourceSpec) updateMethod() string {
	if r.UpdateVerb != "" {
		return r.UpdateVerb
	}
	return "PUT"
}

func resourceNames() []string {
	out := make([]string, 0, len(resourceCatalog))
	for _, r := range resourceCatalog {
		out = append(out, r.Aliases[0])
	}
	return out
}
