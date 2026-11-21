package cmd

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strconv"

	"github.com/spf13/cobra"
)

var (
	llmCatalogProvider   string
	llmCatalogQuery      string
	llmCatalogCapability string
	llmCatalogRegistered string
	llmCatalogPageSize   int
)

var llmCmd = &cobra.Command{
	Use:   "llm",
	Short: "LLM catalog, sync, probe, and shared provider credentials",
}

var llmCatalogCmd = &cobra.Command{
	Use:   "catalog",
	Short: "List upstream models from Bifrost with Gratia guidance overlay",
	Run: func(cmd *cobra.Command, args []string) {
		q := url.Values{}
		if llmCatalogProvider != "" {
			q.Set("provider", llmCatalogProvider)
		}
		if llmCatalogQuery != "" {
			q.Set("q", llmCatalogQuery)
		}
		if llmCatalogCapability != "" {
			q.Set("capability", llmCatalogCapability)
		}
		if llmCatalogRegistered != "" {
			switch llmCatalogRegistered {
			case "true", "yes", "1":
				q.Set("registered", "true")
			case "false", "no", "0":
				q.Set("registered", "false")
			default:
				dief("invalid --registered %q (use true|false|yes|no)", llmCatalogRegistered)
			}
		}
		if llmCatalogPageSize > 0 {
			q.Set("page_size", strconv.Itoa(llmCatalogPageSize))
		}
		path := "/api/v1/llm/catalog"
		if enc := q.Encode(); enc != "" {
			path += "?" + enc
		}
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), path, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var llmSyncStatusCmd = &cobra.Command{
	Use:   "sync-status",
	Short: "Show Bifrost sync status for registered LLMs (admin)",
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), "/api/v1/llm/sync-status", &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var llmReconcileCmd = &cobra.Command{
	Use:   "reconcile",
	Short: "Queue Bifrost reconcile job for all registered LLMs (admin)",
	Run: func(cmd *cobra.Command, args []string) {
		if !confirmDanger("Queue Bifrost reconcile for all LLMs?") {
			fmt.Println("Cancelled")
			return
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/llm/reconcile", map[string]any{}, &out); err != nil {
			die(err)
		}
		fmt.Println("Reconcile queued")
		printValue(out)
	},
}

var llmProvidersCmd = &cobra.Command{
	Use:     "providers",
	Aliases: []string{"provider"},
	Short:   "Shared upstream provider credentials (gratia.llm_providers)",
}

var llmProvidersListCmd = &cobra.Command{
	Use:   "list",
	Short: "List shared provider credentials",
	Run: func(cmd *cobra.Command, args []string) {
		getLLMProviders("")
	},
}

var llmProvidersGetCmd = &cobra.Command{
	Use:   "get NAME|ID",
	Short: "Get one shared provider credential",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		getLLMProviders(args[0])
	},
}

func getLLMProviders(name string) {
	getSimpleList("/api/v1/llm/providers", name, []string{"name"},
		[]string{"ID", "Name", "Kind", "Enabled", "HasKey"},
		func(m map[string]any) []string {
			hasKey := field(m, "has_api_key", "hasApiKey")
			if hasKey == "" {
				hasKey = "false"
			}
			return []string{
				shortID(field(m, "id")),
				field(m, "name"),
				field(m, "kind"),
				field(m, "enabled"),
				hasKey,
			}
		})
}

var llmTestCmd = &cobra.Command{
	Use:   "test NAME|ID",
	Short: "Probe an LLM via Bifrost (POST /api/v1/llm/test-connection)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		spec, err := lookupResource("llms")
		if err != nil {
			die(err)
		}
		id := resolveResourceID(spec, args[0])
		c := newClient()
		var out map[string]any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/llm/test-connection", map[string]any{
			"llm_id": id,
		}, &out); err != nil {
			die(err)
		}
		ok, _ := out["success"].(bool)
		if !ok {
			msg, _ := out["error"].(string)
			if msg == "" {
				msg = "probe failed"
			}
			dief("probe failed: %s", msg)
		}
		fmt.Println("OK", shortID(id))
		printValue(out)
	},
}

func init() {
	rootCmd.AddCommand(llmCmd)
	llmCmd.AddCommand(llmCatalogCmd)
	llmCmd.AddCommand(llmSyncStatusCmd)
	llmCmd.AddCommand(llmReconcileCmd)
	llmCmd.AddCommand(llmTestCmd)
	llmCmd.AddCommand(llmProvidersCmd)

	llmProvidersCmd.AddCommand(llmProvidersListCmd)
	llmProvidersCmd.AddCommand(llmProvidersGetCmd)
	llmProvidersCmd.AddCommand(llmProvidersCreateCmd)
	llmProvidersCmd.AddCommand(llmProvidersUpdateCmd)
	llmProvidersCmd.AddCommand(llmProvidersDeleteCmd)

	llmCatalogCmd.Flags().StringVar(&llmCatalogProvider, "provider", "", "Upstream provider (openrouter, openai, …)")
	llmCatalogCmd.Flags().StringVar(&llmCatalogQuery, "q", "", "Search query")
	llmCatalogCmd.Flags().StringVar(&llmCatalogCapability, "capability", "", "Filter: tools|vision|reasoning|embeddings")
	llmCatalogCmd.Flags().StringVar(&llmCatalogRegistered, "registered", "", "Filter registered: true|false|yes|no")
	llmCatalogCmd.Flags().IntVar(&llmCatalogPageSize, "page-size", 30, "Page size")

	llmReconcileCmd.Flags().BoolVarP(&crudYes, "yes", "y", false, "Skip confirmation")
}
