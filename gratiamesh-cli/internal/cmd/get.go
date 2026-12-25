package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var (
	getLimit  int
	getOffset int
	getStatus string
	getKind   string
	getWide   bool
	getWatch  bool
	getWatchInterval time.Duration
)

var getCmd = &cobra.Command{
	Use:   "get RESOURCE [NAME|ID]",
	Short: "List or get resources (agents, llms, knowledge, datasources/connections, data-retrievers, tools, mcp, sandboxes, users, jobs)",
	Args:  cobra.RangeArgs(1, 2),
	ValidArgs: []string{
		"agents", "agent-channels", "llms", "llm-providers", "knowledge", "data-products", "datasources", "connections", "data-retrievers", "tools", "mcp", "sandboxes", "users", "jobs",
	},
	Run: func(cmd *cobra.Command, args []string) {
		runOnce := func() {
			runGet(args)
		}
		if !getWatch {
			runOnce()
			return
		}
		for {
			runOnce()
			fmt.Fprintln(os.Stderr, "---")
			time.Sleep(getWatchInterval)
		}
	},
}

func runGet(args []string) {
		resource := args[0]
		var name string
		if len(args) > 1 {
			name = args[1]
		}
		switch resource {
		case "jobs":
			getJobs(name)
		case "agents":
			getSimpleList("/api/v1/agents", name, []string{"indicator", "name"},
				[]string{"ID", "Indicator", "Name", "Type", "Enabled"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						field(m, "indicator"),
						truncate(field(m, "name"), 28),
						field(m, "agent_type", "agentType", "type"),
						field(m, "enabled"),
					}
				})
		case "agent-channels", "channels":
			getAgentChannels(name)
		case "llms":
			getSimpleList("/api/v1/llm", name, []string{"name"},
				[]string{"ID", "Name", "Provider", "Model", "Enabled"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						truncate(field(m, "name"), 24),
						field(m, "provider", "provider_name"),
						truncate(field(m, "model", "model_name"), 28),
						field(m, "enabled"),
					}
				})
		case "llm-providers", "llm-provider", "llmproviders":
			getLLMProviders(name)
		case "knowledge":
			getSimpleList("/api/v1/knowledge", name, []string{"name"},
				[]string{"ID", "Name", "Source", "Docs"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						truncate(field(m, "name"), 28),
						field(m, "source_type", "sourceType"),
						field(m, "document_count", "documentCount", "docs"),
					}
				})
		case "data-products", "data_products", "dataproducts":
			getDataProducts(name)
		case "glossary", "glossaries":
			getGlossary(name)
		case "datasources", "datasource", "connections", "connection":
			getSimpleList("/api/v1/datasources", name, []string{"name", "slug"},
				[]string{"ID", "Name", "Kind", "Status"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						truncate(field(m, "name"), 28),
						field(m, "kind"),
						field(m, "status"),
					}
				})
		case "data-retrievers", "data-retriever", "retrievers", "sql-ingest":
			getSimpleList("/api/v1/data-retrievers", name, []string{"name"},
				[]string{"ID", "Name", "Type", "Knowledge", "Enabled"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						truncate(field(m, "name"), 24),
						field(m, "type"),
						shortID(field(m, "knowledgeId", "knowledge_id")),
						field(m, "enabled"),
					}
				})
		case "tools":
			getSimpleList("/api/v1/tools", name, []string{"name"},
				[]string{"ID", "Name", "Type", "Enabled"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						truncate(field(m, "name"), 28),
						field(m, "tool_type", "toolType"),
						field(m, "enabled"),
					}
				})
		case "mcp", "mcp-servers":
			getSimpleList("/api/v1/mcp/servers", name, []string{"name"},
				[]string{"ID", "Name", "URL", "Enabled"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						truncate(field(m, "name"), 24),
						truncate(field(m, "url"), 48),
						field(m, "enabled"),
					}
				})
		case "sandboxes":
			getSimpleList("/api/v1/sandboxes", name, []string{"name"},
				[]string{"ID", "Name", "Lang", "Status"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						truncate(field(m, "name"), 24),
						field(m, "runtimeLanguage", "runtime_language"),
						field(m, "status"),
					}
				})
		case "users":
			getSimpleList("/api/v1/users", name, []string{"email", "name"},
				[]string{"ID", "Email", "Name", "Role"},
				func(m map[string]any) []string {
					return []string{
						shortID(field(m, "id")),
						truncate(field(m, "email"), 32),
						truncate(field(m, "name", "full_name"), 20),
						field(m, "role", "is_admin"),
					}
				})
		default:
			dief("Unknown resource: %s\nSupported: agents agent-channels llms llm-providers knowledge data-products glossary datasources|connections data-retrievers|sql-ingest tools mcp sandboxes users jobs", resource)
		}
}

func getDataProducts(ref string) {
	c := newClient()
	if strings.TrimSpace(ref) != "" {
		id, err := resolveDataProductID(ref)
		if err != nil {
			die(err)
		}
		path := "/api/v1/knowledge/catalog/products/" + id
		var raw any
		if err := c.GetJSON(context.Background(), path, &raw); err != nil {
			die(err)
		}
		printValue(raw)
		return
	}
	q := url.Values{}
	if getStatus != "" {
		q.Set("status", getStatus)
	}
	path := "/api/v1/knowledge/catalog/products"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	var raw any
	if err := c.GetJSON(context.Background(), path, &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items", "data_products")
	headers := []string{"ID", "Name", "Status", "Kind", "Key"}
	var rows [][]string
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		rows = append(rows, []string{
			shortID(field(m, "id")),
			truncate(field(m, "display_name", "name"), 28),
			field(m, "status"),
			field(m, "kind"),
			truncate(field(m, "product_key"), 24),
		})
	}
	printTableOrJSON(headers, rows, raw)
}

// getAgentChannels lists channels for one agent (required NAME|ID|indicator).
func getAgentChannels(agentRef string) {
	if strings.TrimSpace(agentRef) == "" {
		dief("usage: gratiamesh get agent-channels <agent-name|indicator|id>")
	}
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/agents", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items", "data", "agents")
	agent, err := findByNameOrID(items, []string{"indicator", "name"}, agentRef)
	if err != nil {
		die(err)
	}
	id := field(agent, "id")
	var chRaw any
	if err := c.GetJSON(context.Background(), "/api/v1/agents/"+id+"/channels", &chRaw); err != nil {
		die(err)
	}
	channels := normalizeList(chRaw, "channels", "items", "data")
	headers := []string{"ID", "Kind", "Name", "Enabled", "KeyPrefix", "LastUsed"}
	var rows [][]string
	for _, it := range channels {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		rows = append(rows, []string{
			shortID(field(m, "id")),
			field(m, "kind"),
			truncate(field(m, "name"), 24),
			field(m, "enabled"),
			field(m, "key_prefix", "keyPrefix"),
			truncate(field(m, "last_used_at", "lastUsedAt"), 20),
		})
	}
	printTableOrJSON(headers, rows, chRaw)
}

func getSimpleList(path, name string, nameKeys, headers []string, rowFn func(map[string]any) []string) {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), path, &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items", "data", "agents", "tools", "users", "sandboxes", "llms", "servers")
	if name != "" {
		m, err := findByNameOrID(items, nameKeys, name)
		if err != nil {
			die(err)
		}
		printValue(m)
		return
	}
	var rows [][]string
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		rows = append(rows, rowFn(m))
	}
	printTableOrJSON(headers, rows, raw)
}

func getJobs(name string) {
	c := newClient()
	q := url.Values{}
	q.Set("limit", strconv.Itoa(getLimit))
	q.Set("offset", strconv.Itoa(getOffset))
	if getStatus != "" {
		q.Set("status", getStatus)
	}
	if getKind != "" {
		q.Set("kind", getKind)
	}
	path := "/api/v1/admin/background-jobs?" + q.Encode()

	if name != "" {
		var one any
		if err := c.GetJSON(context.Background(), "/api/v1/admin/background-jobs/"+name, &one); err != nil {
			die(err)
		}
		printValue(one)
		return
	}

	var result map[string]any
	if err := c.JSON(context.Background(), http.MethodGet, path, nil, &result); err != nil {
		die(err)
	}
	items := normalizeList(result, "jobs", "items")
	headers := []string{"ID", "Kind", "Status", "Attempts", "Priority", "Error", "Created"}
	if getWide {
		headers = append(headers, "Updated")
	}
	var rows [][]string
	for _, it := range items {
		j, ok := it.(map[string]any)
		if !ok {
			continue
		}
		row := []string{
			shortID(field(j, "id")),
			field(j, "kind"),
			field(j, "status"),
			field(j, "attempts"),
			field(j, "priority"),
			truncate(field(j, "error", "last_error"), 40),
			formatTime(field(j, "created_at", "createdAt")),
		}
		if getWide {
			row = append(row, formatTime(field(j, "updated_at", "updatedAt")))
		}
		rows = append(rows, row)
	}
	printTableOrJSON(headers, rows, result)
}

func init() {
	rootCmd.AddCommand(getCmd)
	getCmd.Flags().IntVar(&getLimit, "limit", 50, "Maximum number of items")
	getCmd.Flags().IntVar(&getOffset, "offset", 0, "Offset for pagination")
	getCmd.Flags().StringVar(&getStatus, "status", "", "Filter jobs by status (pending|running|failed|completed)")
	getCmd.Flags().StringVar(&getKind, "kind", "", "Filter jobs by kind")
	getCmd.Flags().BoolVarP(&getWide, "wide", "w", false, "Show extra columns")
	getCmd.Flags().BoolVar(&getWatch, "watch", false, "Refresh output periodically")
	getCmd.Flags().DurationVar(&getWatchInterval, "interval", 5*time.Second, "Watch refresh interval")
}
