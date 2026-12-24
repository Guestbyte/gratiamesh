package cmd

import (
	"context"
	"encoding/json"
	"os"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

var aclCmd = &cobra.Command{
	Use:   "acl",
	Short: "Resource access lists (agent, knowledge, data_product) and effective access",
}

func normalizeACLType(t string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "agent", "agents":
		return "agent", nil
	case "knowledge", "collection", "collections":
		return "knowledge", nil
	case "data_product", "data-product", "data-products", "dp":
		return "data_product", nil
	}
	return "", fmt.Errorf("invalid resource type %q (want agent|knowledge|data_product)", t)
}

// resolveACLResourceID accepts a UUID or a name of the agent, knowledge collection or data product.
func resolveACLResourceID(rtype, ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if isUUID(ref) {
		return ref, nil
	}
	if rtype == "data_product" {
		return resolveDataProductID(ref)
	}
	path, keys := "/api/v1/agents", []string{"indicator", "name"}
	if rtype == "knowledge" {
		path, keys = "/api/v1/knowledge", []string{"name"}
	}
	var raw any
	if err := newClient().GetJSON(context.Background(), path, &raw); err != nil {
		return "", err
	}
	m, err := findByNameOrID(normalizeList(raw, "items", "data", "agents"), keys, ref)
	if err != nil {
		return "", err
	}
	return field(m, "id"), nil
}

func aclArgs(args []string) (string, string) {
	rtype, err := normalizeACLType(args[0])
	if err != nil {
		die(err)
	}
	id, err := resolveACLResourceID(rtype, args[1])
	if err != nil {
		die(err)
	}
	return rtype, id
}

func printACL(raw any) {
	m, _ := raw.(map[string]any)
	var rows [][]string
	for _, it := range normalizeList(m["entries"]) {
		e, ok := it.(map[string]any)
		if !ok {
			continue
		}
		rows = append(rows, []string{
			field(e, "subject_type"),
			shortID(field(e, "subject_id")),
			field(e, "email", "group"),
			field(e, "access_level"),
		})
	}
	if len(rows) == 0 && strings.ToLower(outputFmt) == "table" {
		fmt.Println("No ACL entries (resource is open)")
	}
	printTableOrJSON([]string{"SubjectType", "SubjectID", "Subject", "Access"}, rows, raw)
}

var aclGetCmd = &cobra.Command{
	Use:   "get <agent|knowledge|data_product> RESOURCE",
	Short: "Show the access list of a resource",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		rtype, id := aclArgs(args)
		var raw any
		q := url.Values{"resource_type": {rtype}, "resource_id": {id}}
		if err := newClient().GetJSON(context.Background(), "/api/v1/resource-acl?"+q.Encode(), &raw); err != nil {
			die(err)
		}
		printACL(raw)
	},
}

// splitACLLevel splits "subject[:read|write]" (default read).
func splitACLLevel(spec string) (string, string, error) {
	subject, level := spec, "read"
	if i := strings.LastIndex(spec, ":"); i > 0 {
		if l := strings.ToLower(spec[i+1:]); l == "read" || l == "write" {
			subject, level = spec[:i], l
		}
	}
	if strings.TrimSpace(subject) == "" {
		return "", "", fmt.Errorf("empty subject in %q", spec)
	}
	return strings.TrimSpace(subject), level, nil
}

// aclSubjectName resolves a user UUID to its email or a group UUID to its name,
// because PUT /api/v1/resource-acl identifies subjects by email / group name.
func aclSubjectName(kind, ref string) (string, error) {
	if !isUUID(ref) {
		return ref, nil
	}
	path, key := "/api/v1/users", "email"
	if kind == "group" {
		path, key = "/api/v1/rbac/groups", "name"
	}
	var raw any
	if err := newClient().GetJSON(context.Background(), path, &raw); err != nil {
		return "", err
	}
	for _, it := range normalizeList(raw, "items", "groups", "users") {
		if m, ok := it.(map[string]any); ok && strings.EqualFold(field(m, "id"), ref) {
			return field(m, key), nil
		}
	}
	return "", fmt.Errorf("%s not found: %s", kind, ref)
}

var (
	aclUsers  []string
	aclGroups []string
	aclClear  bool
)

var aclSetCmd = &cobra.Command{
	Use:   "set <agent|knowledge|data_product> RESOURCE",
	Short: "Replace the access list of a resource",
	Long: `Replace the access list of a resource (the list is replaced, not merged).

Subjects are given by email / group name, or by UUID:
  --user  EMAIL|UUID[:read|write]   allow a user (repeatable, default level read)
  --group NAME|UUID[:read|write]    allow a group (repeatable, default level read)
  --clear                           remove every entry (resource becomes open)

Examples:
  gratiamesh acl set data_product sales --user ana@example.com:read --group finance:write
  gratiamesh acl set agent support-bot --user ana@example.com
  gratiamesh acl set knowledge hr-docs --clear`,
	Args: cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		if aclClear && (len(aclUsers) > 0 || len(aclGroups) > 0) {
			dief("--clear cannot be combined with --user/--group")
		}
		if !aclClear && len(aclUsers) == 0 && len(aclGroups) == 0 {
			dief("provide --user/--group entries or --clear")
		}
		rtype, id := aclArgs(args)
		entries := []map[string]any{}
		add := func(kind, key string, specs []string) {
			for _, s := range specs {
				ref, level, err := splitACLLevel(s)
				if err != nil {
					die(err)
				}
				name, err := aclSubjectName(kind, ref)
				if err != nil {
					die(err)
				}
				entries = append(entries, map[string]any{"subject_type": kind, key: name, "access_level": level})
			}
		}
		add("user", "email", aclUsers)
		add("group", "group", aclGroups)
		body := map[string]any{"resource_type": rtype, "resource_id": id, "entries": entries}
		var raw any
		if err := newClient().JSON(context.Background(), http.MethodPut, "/api/v1/resource-acl", body, &raw); err != nil {
			die(err)
		}
		printACL(raw)
	},
}

var aclEffUser string

var aclEffectiveAccessCmd = &cobra.Command{
	Use:   "effective-access AGENT --user USER",
	Short: "Simulate what a user can access through an agent",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		agentID, err := resolveACLResourceID("agent", args[0])
		if err != nil {
			die(err)
		}
		userID, err := resolveUserID(aclEffUser)
		if err != nil {
			die(err)
		}
		var raw map[string]any
		if err := newClient().GetJSON(context.Background(), "/api/v1/agents/"+agentID+"/effective-access?user_id="+url.QueryEscape(userID), &raw); err != nil {
			die(err)
		}
		yn := func(v any) string {
			if b, _ := v.(bool); b {
				return "allowed"
			}
			return "denied"
		}
		rows := [][]string{{"agent", shortID(agentID), args[0], yn(raw["agent_allowed"]), ""}}
		for _, it := range normalizeList(raw["knowledge"]) {
			if m, ok := it.(map[string]any); ok {
				detail := ""
				if n, ok := m["restricted_documents"].(float64); ok && n > 0 {
					detail = fmt.Sprintf("restricted_docs=%d", int(n))
				}
				rows = append(rows, []string{"knowledge", shortID(field(m, "id")), field(m, "name"), yn(m["allowed"]), detail})
			}
		}
		for _, it := range normalizeList(raw["data_products"]) {
			if m, ok := it.(map[string]any); ok {
				var parts []string
				if denied, _ := m["row_access_denied"].(bool); denied {
					parts = append(parts, "rls=denied")
				} else if rr := normalizeList(m["row_rules"]); len(rr) > 0 {
					parts = append(parts, fmt.Sprintf("rls=%d", len(rr)))
				}
				if mc, ok := m["masked_columns"].(map[string]any); ok && len(mc) > 0 {
					var cols []string
					for k, v := range mc {
						cols = append(cols, fmt.Sprintf("%s:%v", k, v))
					}
					parts = append(parts, "pii="+strings.Join(cols, ","))
				}
				rows = append(rows, []string{"data_product", shortID(field(m, "id")), field(m, "name"), field(m, "access_level"), strings.Join(parts, " ")})
			}
		}
		printTableOrJSON([]string{"Kind", "ID", "Name", "Access", "V2"}, rows, raw)
	},
}

var (
	aclRLSFile  string
	aclRLSClear bool
)

var aclRLSCmd = &cobra.Command{
	Use:   "rls",
	Short: "Row-level security rules on a data product",
}

func printRLSRules(raw any) {
	items := normalizeList(raw, "rules")
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		subj := field(m, "subject_type")
		if g := field(m, "group"); g != "" {
			subj += ":" + g
		} else if e := field(m, "email"); e != "" {
			subj += ":" + e
		} else if sid := field(m, "subject_id"); sid != "" {
			subj += ":" + shortID(sid)
		}
		val := field(m, "value_ref")
		if val == "" {
			val = field(m, "value")
		}
		rows = append(rows, []string{subj, field(m, "column_name"), field(m, "operator"), val})
	}
	printTableOrJSON([]string{"Subject", "Column", "Op", "Value"}, rows, raw)
}

var aclRLSGetCmd = &cobra.Command{
	Use:   "get DP",
	Short: "Show RLS row rules for a data product",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		dpID := dpIDArg(args[0])
		var raw any
		if err := newClient().GetJSON(context.Background(), "/api/v1/data-products/"+dpID+"/row-rules", &raw); err != nil {
			die(err)
		}
		printRLSRules(raw)
	},
}

var aclRLSSetCmd = &cobra.Command{
	Use:   "set DP",
	Short: "Replace RLS row rules for a data product (--file rules.json or --clear)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if aclRLSClear && aclRLSFile != "" {
			dief("--clear cannot be combined with --file")
		}
		if !aclRLSClear && aclRLSFile == "" {
			dief("provide --file rules.json or --clear")
		}
		dpID := dpIDArg(args[0])
		var rules []any
		if !aclRLSClear {
			b, err := os.ReadFile(aclRLSFile)
			if err != nil {
				die(err)
			}
			var wrapper struct {
				Rules []any `json:"rules"`
			}
			if err := json.Unmarshal(b, &rules); err != nil {
				if err2 := json.Unmarshal(b, &wrapper); err2 != nil {
					dief("invalid rules JSON: %v", err)
				}
				rules = wrapper.Rules
			}
		}
		if rules == nil {
			rules = []any{}
		}
		var raw any
		if err := newClient().JSON(context.Background(), http.MethodPut, "/api/v1/data-products/"+dpID+"/row-rules", map[string]any{"rules": rules}, &raw); err != nil {
			die(err)
		}
		printRLSRules(raw)
	},
}

func init() {
	rootCmd.AddCommand(aclCmd)
	aclCmd.AddCommand(aclGetCmd, aclSetCmd, aclEffectiveAccessCmd, aclRLSCmd)
	aclRLSCmd.AddCommand(aclRLSGetCmd, aclRLSSetCmd)
	aclRLSSetCmd.Flags().StringVar(&aclRLSFile, "file", "", "Path to JSON file containing rules array or {rules: [...]}")
	aclRLSSetCmd.Flags().BoolVar(&aclRLSClear, "clear", false, "Remove all RLS rules (all rows visible)")
	aclSetCmd.Flags().StringArrayVar(&aclUsers, "user", nil, "User EMAIL|UUID[:read|write] (repeatable)")
	aclSetCmd.Flags().StringArrayVar(&aclGroups, "group", nil, "Group NAME|UUID[:read|write] (repeatable)")
	aclSetCmd.Flags().BoolVar(&aclClear, "clear", false, "Remove all ACL entries (resource becomes open)")
	aclEffectiveAccessCmd.Flags().StringVar(&aclEffUser, "user", "", "Target user UUID or email")
	_ = aclEffectiveAccessCmd.MarkFlagRequired("user")
}
