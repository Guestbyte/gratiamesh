package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/spf13/cobra"
)

func resolveDatasourceID(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if isUUID(ref) {
		return ref, nil
	}
	var raw any
	if err := newClient().GetJSON(context.Background(), "/api/v1/datasources", &raw); err != nil {
		return "", err
	}
	for _, it := range normalizeList(raw, "items", "datasources", "data") {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		for _, k := range []string{"name", "slug"} {
			if v := field(m, k); v != "" && strings.EqualFold(v, ref) {
				return field(m, "id"), nil
			}
		}
	}
	return "", fmt.Errorf("connection (datasource) not found: %s", ref)
}

func resolveAgentIDOrIndicator(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if isUUID(ref) {
		return ref, nil
	}
	var raw any
	if err := newClient().GetJSON(context.Background(), "/api/v1/agents", &raw); err != nil {
		return "", err
	}
	for _, it := range normalizeList(raw, "items", "agents", "data") {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		for _, k := range []string{"indicator", "name"} {
			if v := field(m, k); v != "" && strings.EqualFold(v, ref) {
				return field(m, "id"), nil
			}
		}
	}
	return "", fmt.Errorf("agent not found: %s", ref)
}

func splitCSVLower(s string) []string {
	var out []string
	for _, part := range strings.Split(s, ",") {
		p := strings.ToLower(strings.TrimSpace(part))
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// --- gratiamesh connections ... ---

var connectionsCmd = &cobra.Command{
	Use:     "connections",
	Aliases: []string{"conn", "datasources"},
	Short:   "Manage Connections (probe, sql-access, discover-dp)",
}

var connProbeCmd = &cobra.Command{
	Use:   "probe NAME|ID",
	Short: "Probe a Connection's connectivity",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := resolveDatasourceID(args[0])
		if err != nil {
			return err
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPost, "/api/v1/datasources/"+id+"/probe", nil, &out); err != nil {
			return err
		}
		m, _ := out.(map[string]any)
		printTableOrJSON([]string{"OK", "Status", "Message"}, [][]string{{
			asString(m["ok"]),
			field(m, "status"),
			field(m, "message"),
		}}, out)
		return nil
	},
}

var connSQLAccessCmd = &cobra.Command{
	Use:   "sql-access",
	Short: "Get or set config.sql_access on a Postgres Connection",
}

var connSQLAccessGetCmd = &cobra.Command{
	Use:   "get NAME|ID",
	Short: "Show sql_access configuration for a Connection",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := resolveDatasourceID(args[0])
		if err != nil {
			return err
		}
		var ds map[string]any
		if err := newClient().GetJSON(context.Background(), "/api/v1/datasources/"+id, &ds); err != nil {
			return err
		}
		cfg, _ := ds["config"].(map[string]any)
		sa, _ := cfg["sql_access"].(map[string]any)
		if sa == nil {
			sa = map[string]any{}
		}
		printTableOrJSON([]string{"Enabled", "AllowedSchemas", "MaxRows", "TimeoutMs", "RatePerMin"}, [][]string{{
			asString(sa["enabled"]),
			asString(sa["allowed_schemas"]),
			asString(sa["max_rows"]),
			asString(sa["statement_timeout_ms"]),
			asString(sa["rate_per_min"]),
		}}, sa)
		return nil
	},
}

var connSQLAccessData string

var connSQLAccessSetCmd = &cobra.Command{
	Use:   "set NAME|ID -d '{...}'",
	Short: "Update config.sql_access on a Connection",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(connSQLAccessData) == "" {
			return fmt.Errorf("-d/--data JSON payload is required")
		}
		var sa map[string]any
		if err := json.Unmarshal([]byte(connSQLAccessData), &sa); err != nil {
			return fmt.Errorf("invalid JSON in -d: %w", err)
		}
		id, err := resolveDatasourceID(args[0])
		if err != nil {
			return err
		}
		var ds map[string]any
		if err := newClient().GetJSON(context.Background(), "/api/v1/datasources/"+id, &ds); err != nil {
			return err
		}
		cfg, _ := ds["config"].(map[string]any)
		if cfg == nil {
			cfg = map[string]any{}
		}
		cfg["sql_access"] = sa
		body := map[string]any{
			"name":   field(ds, "name"),
			"slug":   field(ds, "slug"),
			"kind":   field(ds, "kind"),
			"config": cfg,
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPut, "/api/v1/datasources/"+id, body, &out); err != nil {
			return err
		}
		printTableOrJSON([]string{"ID", "Name", "Status"}, [][]string{{
			shortID(id), field(ds, "name"), "updated",
		}}, out)
		return nil
	},
}

var (
	discoverSchemas      string
	discoverIncludeViews bool
	discoverDryRun       bool
)

var connDiscoverDPCmd = &cobra.Command{
	Use:   "discover-dp NAME|ID",
	Short: "Discover tables/views from a Postgres Connection and create candidate Data Products",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id, err := resolveDatasourceID(args[0])
		if err != nil {
			return err
		}
		body := map[string]any{
			"include_views": discoverIncludeViews,
			"dry_run":       discoverDryRun,
		}
		if ss := splitCSVLower(discoverSchemas); len(ss) > 0 {
			body["schemas"] = ss
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPost, "/api/v1/datasources/"+id+"/discover-data-products", body, &out); err != nil {
			return err
		}
		m, _ := out.(map[string]any)
		var rows [][]string
		for _, it := range normalizeList(m["candidates"]) {
			cm, ok := it.(map[string]any)
			if !ok {
				continue
			}
			rows = append(rows, []string{
				field(cm, "schema") + "." + field(cm, "relation"),
				field(cm, "kind"),
				field(cm, "action"),
				field(cm, "status"),
				asString(cm["suggested_pii"]),
			})
		}
		printTableOrJSON([]string{"Relation", "Kind", "Action", "Status", "SuggestedPII"}, rows, out)
		return nil
	},
}

// --- gratiamesh data-products test-query DP ---

var (
	dpTestQuerySQL   string
	dpTestQueryLimit int
)

var dpTestQueryCmd = &cobra.Command{
	Use:   "test-query DP",
	Short: "Run a read-only preview query against a sql_query Data Product",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dpID, err := resolveDataProductID(args[0])
		if err != nil {
			return err
		}
		body := map[string]any{"limit": dpTestQueryLimit}
		if strings.TrimSpace(dpTestQuerySQL) != "" {
			body["sql"] = strings.TrimSpace(dpTestQuerySQL)
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/catalog/products/"+dpID+"/test-query", body, &out); err != nil {
			return err
		}
		m, _ := out.(map[string]any)
		res, _ := m["result"].(map[string]any)
		var headers []string
		for _, c := range normalizeList(res["columns"]) {
			headers = append(headers, asString(c))
		}
		var rows [][]string
		for _, r := range normalizeList(res["rows"]) {
			arr, _ := r.([]any)
			var row []string
			for _, v := range arr {
				row = append(row, truncate(asString(v), 40))
			}
			rows = append(rows, row)
		}
		if len(headers) == 0 {
			headers = []string{"Result"}
		}
		printTableOrJSON(headers, rows, out)
		return nil
	},
}

// --- gratiamesh agents sql-connections list|set|remove AGENT ---

var agentsCmd = &cobra.Command{
	Use:   "agents",
	Short: "Agent-specific operations (sql-connections)",
}

var agentSQLConnsCmd = &cobra.Command{
	Use:   "sql-connections",
	Short: "Manage Mode B direct SQL Connection bindings on an agent",
}

func fetchAgentMap(id string) (map[string]any, error) {
	var ag map[string]any
	if err := newClient().GetJSON(context.Background(), "/api/v1/agents/"+id, &ag); err != nil {
		return nil, err
	}
	return ag, nil
}

func extractSQLConnections(ag map[string]any) []map[string]any {
	cp, _ := ag["context_policy"].(map[string]any)
	if cp == nil {
		cp, _ = ag["contextPolicy"].(map[string]any)
	}
	var out []map[string]any
	if cp == nil {
		return out
	}
	for _, it := range normalizeList(cp["sql_connections"]) {
		if m, ok := it.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

func saveAgentSQLConnections(id string, ag map[string]any, conns []map[string]any) (any, error) {
	cp, _ := ag["context_policy"].(map[string]any)
	if cp == nil {
		cp, _ = ag["contextPolicy"].(map[string]any)
	}
	if cp == nil {
		cp = map[string]any{}
	}
	if len(conns) > 0 {
		cp["sql_connections"] = conns
	} else {
		delete(cp, "sql_connections")
	}
	body := map[string]any{
		"name":              field(ag, "name"),
		"agent_type":        field(ag, "agent_type"),
		"description":       field(ag, "description"),
		"system_prompt":     field(ag, "system_prompt"),
		"enabled":           ag["enabled"],
		"llm_id":            ag["llm_id"],
		"temperature":       ag["temperature"],
		"knowledge_ids":     ag["knowledge_ids"],
		"data_product_ids":  ag["data_product_ids"],
		"chat_memory_limit": ag["chat_memory_limit"],
		"context_policy":    cp,
	}
	if body["agent_type"] == "" {
		body["agent_type"] = field(ag, "agentType")
	}
	var out any
	if err := newClient().JSON(context.Background(), http.MethodPut, "/api/v1/agents/"+id, body, &out); err != nil {
		return nil, err
	}
	return out, nil
}

var agentSQLConnsListCmd = &cobra.Command{
	Use:   "list AGENT",
	Short: "List Mode B direct SQL connections bound to an agent",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		agID, err := resolveAgentIDOrIndicator(args[0])
		if err != nil {
			return err
		}
		ag, err := fetchAgentMap(agID)
		if err != nil {
			return err
		}
		conns := extractSQLConnections(ag)
		var rows [][]string
		for _, c := range conns {
			rows = append(rows, []string{
				field(c, "datasource_id"),
				asString(c["schemas"]),
				asString(c["tables"]),
				asString(c["max_rows"]),
				asString(c["statement_timeout_ms"]),
				asString(c["rate_per_min"]),
			})
		}
		printTableOrJSON([]string{"DatasourceID", "Schemas", "Tables", "MaxRows", "TimeoutMs", "RatePerMin"}, rows, conns)
		return nil
	},
}

var (
	agSQLDatasource string
	agSQLSchemas    string
	agSQLTables     string
	agSQLMaxRows    int
	agSQLTimeoutMs  int
	agSQLRatePerMin int
)

var agentSQLConnsSetCmd = &cobra.Command{
	Use:   "set AGENT --datasource NAME|ID --schemas s1,s2",
	Short: "Add or update a Mode B direct SQL connection binding on an agent",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(agSQLDatasource) == "" {
			return fmt.Errorf("--datasource is required")
		}
		schemas := splitCSVLower(agSQLSchemas)
		if len(schemas) == 0 {
			return fmt.Errorf("--schemas is required")
		}
		agID, err := resolveAgentIDOrIndicator(args[0])
		if err != nil {
			return err
		}
		dsID, err := resolveDatasourceID(agSQLDatasource)
		if err != nil {
			return err
		}
		ag, err := fetchAgentMap(agID)
		if err != nil {
			return err
		}
		conns := extractSQLConnections(ag)
		entry := map[string]any{
			"datasource_id": dsID,
			"schemas":       schemas,
		}
		if tables := splitCSVLower(agSQLTables); len(tables) > 0 {
			entry["tables"] = tables
		}
		if agSQLMaxRows > 0 {
			entry["max_rows"] = agSQLMaxRows
		}
		if agSQLTimeoutMs > 0 {
			entry["statement_timeout_ms"] = agSQLTimeoutMs
		}
		if agSQLRatePerMin > 0 {
			entry["rate_per_min"] = agSQLRatePerMin
		}
		replaced := false
		for i, c := range conns {
			if strings.EqualFold(field(c, "datasource_id"), dsID) {
				conns[i] = entry
				replaced = true
				break
			}
		}
		if !replaced {
			conns = append(conns, entry)
		}
		out, err := saveAgentSQLConnections(agID, ag, conns)
		if err != nil {
			return err
		}
		printTableOrJSON([]string{"AgentID", "DatasourceID", "Schemas"}, [][]string{{
			shortID(agID), shortID(dsID), strings.Join(schemas, ","),
		}}, out)
		return nil
	},
}

var agentSQLConnsRemoveCmd = &cobra.Command{
	Use:   "remove AGENT --datasource NAME|ID",
	Short: "Remove a Mode B direct SQL connection binding from an agent",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if strings.TrimSpace(agSQLDatasource) == "" {
			return fmt.Errorf("--datasource is required")
		}
		agID, err := resolveAgentIDOrIndicator(args[0])
		if err != nil {
			return err
		}
		dsID, err := resolveDatasourceID(agSQLDatasource)
		if err != nil {
			return err
		}
		ag, err := fetchAgentMap(agID)
		if err != nil {
			return err
		}
		conns := extractSQLConnections(ag)
		var kept []map[string]any
		for _, c := range conns {
			if !strings.EqualFold(field(c, "datasource_id"), dsID) {
				kept = append(kept, c)
			}
		}
		out, err := saveAgentSQLConnections(agID, ag, kept)
		if err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "Removed direct SQL connection %s from agent %s\n", dsID, agID)
		printTableOrJSON([]string{"AgentID", "Remaining"}, [][]string{{
			shortID(agID), fmt.Sprintf("%d", len(kept)),
		}}, out)
		return nil
	},
}

func init() {
	rootCmd.AddCommand(connectionsCmd)
	connectionsCmd.AddCommand(connProbeCmd, connSQLAccessCmd, connDiscoverDPCmd)
	connSQLAccessCmd.AddCommand(connSQLAccessGetCmd, connSQLAccessSetCmd)

	connSQLAccessSetCmd.Flags().StringVarP(&connSQLAccessData, "data", "d", "", "JSON object for config.sql_access")

	connDiscoverDPCmd.Flags().StringVar(&discoverSchemas, "schemas", "", "Comma-separated schema names to inspect")
	connDiscoverDPCmd.Flags().BoolVar(&discoverIncludeViews, "include-views", true, "Include SQL views")
	connDiscoverDPCmd.Flags().BoolVar(&discoverDryRun, "dry-run", false, "Preview candidates without creating Data Products")

	dataProductsCmd.AddCommand(dpTestQueryCmd)
	dpTestQueryCmd.Flags().StringVar(&dpTestQuerySQL, "sql", "", "Optional read-only SELECT SQL to run against the Data Product")
	dpTestQueryCmd.Flags().IntVar(&dpTestQueryLimit, "limit", 5, "Maximum rows to return (1-50)")

	rootCmd.AddCommand(agentsCmd)
	agentsCmd.AddCommand(agentSQLConnsCmd)
	agentSQLConnsCmd.AddCommand(agentSQLConnsListCmd, agentSQLConnsSetCmd, agentSQLConnsRemoveCmd)

	agentSQLConnsSetCmd.Flags().StringVar(&agSQLDatasource, "datasource", "", "Connection name, slug, or UUID")
	agentSQLConnsSetCmd.Flags().StringVar(&agSQLSchemas, "schemas", "", "Comma-separated schemas (required)")
	agentSQLConnsSetCmd.Flags().StringVar(&agSQLTables, "tables", "", "Optional comma-separated schema.table allowlist")
	agentSQLConnsSetCmd.Flags().IntVar(&agSQLMaxRows, "max-rows", 0, "Override max rows")
	agentSQLConnsSetCmd.Flags().IntVar(&agSQLTimeoutMs, "timeout-ms", 0, "Override statement timeout in ms")
	agentSQLConnsSetCmd.Flags().IntVar(&agSQLRatePerMin, "rate-per-min", 0, "Override rate limit (queries/min)")

	agentSQLConnsRemoveCmd.Flags().StringVar(&agSQLDatasource, "datasource", "", "Connection name, slug, or UUID")
}
