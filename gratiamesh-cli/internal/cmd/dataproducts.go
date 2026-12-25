package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool { return uuidRe.MatchString(strings.TrimSpace(s)) }

// resolveDataProductID returns the UUID of a data product given its UUID, name,
// display name or product key (case-insensitive).
func resolveDataProductID(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if isUUID(ref) {
		return ref, nil
	}
	var raw any
	if err := newClient().GetJSON(context.Background(), "/api/v1/knowledge/catalog/products", &raw); err != nil {
		return "", err
	}
	for _, it := range normalizeList(raw, "items", "data_products") {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		for _, k := range []string{"name", "display_name", "product_key"} {
			if v := field(m, k); v != "" && strings.EqualFold(v, ref) {
				return field(m, "id"), nil
			}
		}
	}
	return "", fmt.Errorf("data product not found: %s", ref)
}

// resolveUserID returns the UUID of a user given its UUID or email.
func resolveUserID(ref string) (string, error) {
	ref = strings.TrimSpace(ref)
	if isUUID(ref) {
		return ref, nil
	}
	var raw any
	if err := newClient().GetJSON(context.Background(), "/api/v1/users", &raw); err != nil {
		return "", err
	}
	for _, it := range normalizeList(raw, "items", "users", "data") {
		if m, ok := it.(map[string]any); ok && strings.EqualFold(field(m, "email"), ref) {
			return field(m, "id"), nil
		}
	}
	return "", fmt.Errorf("user not found: %s", ref)
}

func recordsPath(dpID string) string { return "/api/v1/data-products/" + dpID + "/records" }

func printRecords(raw any) {
	items := normalizeList(raw, "items")
	var cols []string
	seen := map[string]bool{"id": true, "external_key": true}
	for _, it := range items {
		m, _ := it.(map[string]any)
		for k := range m {
			if !seen[k] {
				seen[k] = true
				cols = append(cols, k)
			}
		}
	}
	// stable order
	for i := 1; i < len(cols); i++ {
		for j := i; j > 0 && cols[j] < cols[j-1]; j-- {
			cols[j], cols[j-1] = cols[j-1], cols[j]
		}
	}
	headers := append([]string{"ID", "ExternalKey"}, cols...)
	var rows [][]string
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		row := []string{shortID(field(m, "id")), field(m, "external_key")}
		for _, c := range cols {
			row = append(row, truncate(asString(m[c]), 32))
		}
		rows = append(rows, row)
	}
	printTableOrJSON(headers, rows, raw)
}

var (
	dpRecLimit          int
	dpRecOffset         int
	dpRecFilters        []string
	dpRecIncludeDeleted bool
	dpRecData           string
	dpRecExternalKey    string
	dpRecYes            bool
	dpMetricFormula     string
	dpMetricGrain       string
	dpMetricAnchors     string
	dpMetricOwner       string
)

var dataProductsCmd = &cobra.Command{
	Use:     "data-products",
	Aliases: []string{"dp"},
	Short:   "Data product records, materialize, metric contract and certify",
}

var dpRecordsCmd = &cobra.Command{
	Use:   "records",
	Short: "Data product records",
}

func dpIDArg(ref string) string {
	id, err := resolveDataProductID(ref)
	if err != nil {
		die(err)
	}
	return id
}

var dpRecordsListCmd = &cobra.Command{
	Use:   "list DP",
	Short: "List records of a data product",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		q := url.Values{}
		if dpRecLimit > 0 {
			q.Set("limit", strconv.Itoa(dpRecLimit))
		}
		if dpRecOffset > 0 {
			q.Set("offset", strconv.Itoa(dpRecOffset))
		}
		if dpRecIncludeDeleted {
			q.Set("include_deleted", "true")
		}
		for _, f := range dpRecFilters {
			k, v, ok := strings.Cut(f, "=")
			if !ok || strings.TrimSpace(k) == "" {
				dief("invalid --filter %q (want col=value)", f)
			}
			q.Set(strings.TrimSpace(k), v)
		}
		path := recordsPath(dpIDArg(args[0]))
		if enc := q.Encode(); enc != "" {
			path += "?" + enc
		}
		var raw any
		if err := newClient().GetJSON(context.Background(), path, &raw); err != nil {
			die(err)
		}
		printRecords(raw)
	},
}

var dpRecordsGetCmd = &cobra.Command{
	Use:   "get DP RECORD_ID|EXTERNAL_KEY",
	Short: "Get one record by id or external key",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		var out any
		if err := newClient().GetJSON(context.Background(), recordsPath(dpIDArg(args[0]))+"/"+url.PathEscape(args[1]), &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var dpRecordsUpsertCmd = &cobra.Command{
	Use:   "upsert DP --data JSON",
	Short: "Insert or update a record (JSON object of column values)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		var values map[string]any
		if err := json.Unmarshal([]byte(dpRecData), &values); err != nil {
			dief("--data must be a JSON object: %v", err)
		}
		body := map[string]any{"values": values}
		if dpRecExternalKey != "" {
			body["external_key"] = dpRecExternalKey
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPost, recordsPath(dpIDArg(args[0])), body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var dpRecordsDeleteCmd = &cobra.Command{
	Use:   "delete DP RECORD_ID|EXTERNAL_KEY",
	Short: "Soft-delete a record (requires --yes in non-interactive use)",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		id := dpIDArg(args[0])
		prev := crudYes
		crudYes = crudYes || dpRecYes
		ok := confirmDanger(fmt.Sprintf("Delete record %s?", args[1]))
		crudYes = prev
		if !ok {
			fmt.Println("Cancelled")
			return
		}
		if err := newClient().JSON(context.Background(), http.MethodDelete, recordsPath(id)+"/"+url.PathEscape(args[1]), nil, nil); err != nil {
			die(err)
		}
		fmt.Println("Deleted record", args[1])
	},
}

var (
	dpCreateFile      string
	dpCreateData      string
	dpLinkKnowledge   string
	dpLinkMatOn       bool
	dpLinkExtractCfg  string
	dpLinkForce       bool
	dpMatKnowledge    string
	dpMatDryRun       bool
)

var dpCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a custom schema-first data product (draft)",
	Run: func(cmd *cobra.Command, args []string) {
		var raw []byte
		var err error
		if dpCreateFile != "" {
			raw, err = os.ReadFile(dpCreateFile)
			if err != nil {
				die(err)
			}
		} else if dpCreateData != "" {
			raw = []byte(dpCreateData)
		} else {
			dief("provide --file or --data with the data product JSON payload")
		}
		var body any
		if err := json.Unmarshal(raw, &body); err != nil {
			dief("invalid json: %v", err)
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/catalog/products", body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var dpLinksCmd = &cobra.Command{
	Use:   "links DP",
	Short: "List knowledge bases linked to a data product",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		var out any
		if err := newClient().GetJSON(context.Background(), "/api/v1/knowledge/catalog/products/"+dpIDArg(args[0])+"/knowledge-links", &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var dpLinkCmd = &cobra.Command{
	Use:   "link DP",
	Short: "Link a knowledge base to a data product (and optionally set extract_config)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if strings.TrimSpace(dpLinkKnowledge) == "" {
			dief("--knowledge is required")
		}
		body := map[string]any{
			"materialize_on_reindex": dpLinkMatOn,
		}
		if dpLinkForce {
			body["force"] = true
		}
		if strings.TrimSpace(dpLinkExtractCfg) != "" {
			rawCfg := []byte(dpLinkExtractCfg)
			if strings.HasPrefix(dpLinkExtractCfg, "@") {
				var err error
				rawCfg, err = os.ReadFile(strings.TrimPrefix(dpLinkExtractCfg, "@"))
				if err != nil {
					die(err)
				}
			}
			var cfgObj any
			if err := json.Unmarshal(rawCfg, &cfgObj); err != nil {
				dief("invalid --extract-config json: %v", err)
			}
			body["extract_config"] = cfgObj
		}
		var out any
		path := "/api/v1/knowledge/" + dpLinkKnowledge + "/data-products/" + dpIDArg(args[0])
		if err := newClient().JSON(context.Background(), http.MethodPut, path, body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var dpUnlinkCmd = &cobra.Command{
	Use:   "unlink DP",
	Short: "Remove a knowledge base link from a data product",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if strings.TrimSpace(dpLinkKnowledge) == "" {
			dief("--knowledge is required")
		}
		path := "/api/v1/knowledge/" + dpLinkKnowledge + "/data-products/" + dpIDArg(args[0])
		if err := newClient().JSON(context.Background(), http.MethodDelete, path, nil, nil); err != nil {
			die(err)
		}
		printValue(map[string]any{"unlinked": true})
	},
}

var dpMaterializeCmd = &cobra.Command{
	Use:   "materialize DP",
	Short: "Enqueue record materialization (or --dry-run preview) for a data product",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		body := map[string]any{}
		if strings.TrimSpace(dpMatKnowledge) != "" {
			body["knowledge_id"] = strings.TrimSpace(dpMatKnowledge)
		}
		path := "/api/v1/data-products/" + dpIDArg(args[0]) + "/materialize"
		if dpMatDryRun {
			path += "?dry_run=true"
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPost, path, body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var dpMetricContractCmd = &cobra.Command{
	Use:   "metric-contract DP",
	Short: "Update the metric contract (formula, grain, anchors, owner function)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		body := map[string]any{}
		f := cmd.Flags()
		if f.Changed("formula") {
			body["formula"] = dpMetricFormula
		}
		if f.Changed("grain") {
			body["grain"] = dpMetricGrain
		}
		if f.Changed("owner-function") {
			body["owner_function"] = dpMetricOwner
		}
		if f.Changed("anchors") {
			var anchors any
			if json.Unmarshal([]byte(dpMetricAnchors), &anchors) != nil {
				anchors = dpMetricAnchors
			}
			body["anchors"] = anchors
		}
		if len(body) == 0 {
			dief("provide at least one of --formula, --grain, --anchors, --owner-function")
		}
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPatch, "/api/v1/knowledge/catalog/products/"+dpIDArg(args[0])+"/metric-contract", body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var dpCertifyCmd = &cobra.Command{
	Use:   "certify DP",
	Short: "Run the certify gate and promote the data product when it passes",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		var out any
		if err := newClient().JSON(context.Background(), http.MethodPost, "/api/v1/knowledge/catalog/products/"+dpIDArg(args[0])+"/certify", nil, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var (
	dpPIIHandling     string
	dpPIIType         string
	dpPIIUnmaskGroups string
)

var dpPIICmd = &cobra.Command{
	Use:   "pii",
	Short: "Manage PII masking policy on a data product",
}

func printPIIEntries(raw any) {
	items := normalizeList(raw, "entries")
	rows := make([][]string, 0, len(items))
	for _, it := range items {
		m, ok := it.(map[string]any)
		if !ok {
			continue
		}
		var ugs []string
		for _, g := range normalizeList(m["unmask_group_names"]) {
			ugs = append(ugs, fmt.Sprintf("%v", g))
		}
		if len(ugs) == 0 {
			for _, g := range normalizeList(m["unmask_groups"]) {
				ugs = append(ugs, fmt.Sprintf("%v", g))
			}
		}
		rows = append(rows, []string{field(m, "column_name"), field(m, "handling"), field(m, "pii_type"), strings.Join(ugs, ",")})
	}
	printTableOrJSON([]string{"Column", "Handling", "Type", "UnmaskGroups"}, rows, raw)
}

var dpPIIListCmd = &cobra.Command{
	Use:   "list DP",
	Short: "List effective PII rules for a data product",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		var raw any
		if err := newClient().GetJSON(context.Background(), "/api/v1/data-products/"+dpIDArg(args[0])+"/pii", &raw); err != nil {
			die(err)
		}
		printPIIEntries(raw)
	},
}

var dpPIISetCmd = &cobra.Command{
	Use:   "set DP COLUMN",
	Short: "Set PII handling and optional unmask groups for a column",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		groups := []string{}
		for _, part := range strings.Split(dpPIIUnmaskGroups, ",") {
			if p := strings.TrimSpace(part); p != "" {
				groups = append(groups, p)
			}
		}
		body := map[string]any{
			"merge": true,
			"entries": []map[string]any{{
				"column_name":   args[1],
				"pii_type":      dpPIIType,
				"handling":      dpPIIHandling,
				"unmask_groups": groups,
			}},
		}
		var raw any
		if err := newClient().JSON(context.Background(), http.MethodPut, "/api/v1/data-products/"+dpIDArg(args[0])+"/pii", body, &raw); err != nil {
			die(err)
		}
		printPIIEntries(raw)
	},
}

func init() {
	rootCmd.AddCommand(dataProductsCmd)
	dataProductsCmd.AddCommand(dpCreateCmd, dpLinksCmd, dpLinkCmd, dpUnlinkCmd, dpRecordsCmd, dpMaterializeCmd, dpMetricContractCmd, dpCertifyCmd, dpPIICmd)
	dpCreateCmd.Flags().StringVarP(&dpCreateFile, "file", "f", "", "Path to JSON payload for custom data product")
	dpCreateCmd.Flags().StringVarP(&dpCreateData, "data", "d", "", "Inline JSON payload for custom data product")
	dpLinkCmd.Flags().StringVar(&dpLinkKnowledge, "knowledge", "", "Knowledge base UUID")
	dpLinkCmd.Flags().BoolVar(&dpLinkMatOn, "mat-on", false, "Enable materialize_on_reindex")
	dpLinkCmd.Flags().StringVar(&dpLinkExtractCfg, "extract-config", "", "JSON object or @file path for extract_config")
	dpLinkCmd.Flags().BoolVar(&dpLinkForce, "force", false, "Override key_normalize conflict check")
	dpUnlinkCmd.Flags().StringVar(&dpLinkKnowledge, "knowledge", "", "Knowledge base UUID")
	dpMaterializeCmd.Flags().StringVar(&dpMatKnowledge, "knowledge", "", "Optional knowledge base UUID (omit to target all linked KBs)")
	dpMaterializeCmd.Flags().BoolVar(&dpMatDryRun, "dry-run", false, "Preview matched docs and projected row actions without writing")
	dpPIICmd.AddCommand(dpPIIListCmd, dpPIISetCmd)
	dpPIISetCmd.Flags().StringVar(&dpPIIHandling, "handling", "mask", "PII handling: allow|mask|redact|block")
	dpPIISetCmd.Flags().StringVar(&dpPIIType, "pii-type", "custom", "PII type label")
	dpPIISetCmd.Flags().StringVar(&dpPIIUnmaskGroups, "unmask-groups", "", "Comma-separated group names or UUIDs allowed to see unmasked values")
	dpRecordsCmd.AddCommand(dpRecordsListCmd, dpRecordsGetCmd, dpRecordsUpsertCmd, dpRecordsDeleteCmd)

	dpRecordsListCmd.Flags().IntVar(&dpRecLimit, "limit", 0, "Maximum number of records (server default when 0)")
	dpRecordsListCmd.Flags().IntVar(&dpRecOffset, "offset", 0, "Offset for pagination")
	dpRecordsListCmd.Flags().StringArrayVar(&dpRecFilters, "filter", nil, "Column filter col=value (repeatable)")
	dpRecordsListCmd.Flags().BoolVar(&dpRecIncludeDeleted, "include-deleted", false, "Include soft-deleted records")
	dpRecordsUpsertCmd.Flags().StringVarP(&dpRecData, "data", "d", "", "JSON object of column values")
	dpRecordsUpsertCmd.Flags().StringVar(&dpRecExternalKey, "external-key", "", "External key (derived from natural key when omitted)")
	_ = dpRecordsUpsertCmd.MarkFlagRequired("data")
	dpRecordsDeleteCmd.Flags().BoolVarP(&dpRecYes, "yes", "y", false, "Skip confirmation")

	dpMetricContractCmd.Flags().StringVar(&dpMetricFormula, "formula", "", "Metric formula")
	dpMetricContractCmd.Flags().StringVar(&dpMetricGrain, "grain", "", "Metric grain")
	dpMetricContractCmd.Flags().StringVar(&dpMetricAnchors, "anchors", "", "Anchors (JSON, or plain text)")
	dpMetricContractCmd.Flags().StringVar(&dpMetricOwner, "owner-function", "", "Owner function")
}
