package cmd

import (
	"context"
	"fmt"
	"net/http"
	"strings"

	"github.com/spf13/cobra"
)

var llmProvidersCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create shared provider credential from JSON (-f/--data)",
	Run: func(cmd *cobra.Command, args []string) {
		body, err := loadLLMProviderBody(true)
		if err != nil {
			die(err)
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/llm/providers", body, &out); err != nil {
			die(err)
		}
		fmt.Println("Created llm provider")
		printValue(out)
	},
}

var llmProvidersUpdateCmd = &cobra.Command{
	Use:   "update NAME|ID",
	Short: "Update shared provider credential from JSON (-f/--data)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		body, err := loadLLMProviderBody(false)
		if err != nil {
			die(err)
		}
		id := resolveLLMProviderID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPut, "/api/v1/llm/providers/"+id, body, &out); err != nil {
			die(err)
		}
		fmt.Println("Updated llm provider", shortID(id))
		printValue(out)
	},
}

var llmProvidersDeleteCmd = &cobra.Command{
	Use:   "delete NAME|ID",
	Short: "Delete shared provider credential",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveLLMProviderID(args[0])
		if !confirmDanger(fmt.Sprintf("Delete llm provider %s?", args[0])) {
			fmt.Println("Cancelled")
			return
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodDelete, "/api/v1/llm/providers/"+id, nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Deleted llm provider", shortID(id))
		if out != nil {
			printValue(out)
		}
	},
}

func loadLLMProviderBody(requireAPIKey bool) (map[string]any, error) {
	body, err := loadJSONBody()
	if err != nil {
		return nil, err
	}
	if requireAPIKey {
		key := strings.TrimSpace(field(body, "api_key", "apiKey"))
		if key == "" {
			return nil, fmt.Errorf("api_key is required in JSON body")
		}
	}
	return body, nil
}

func resolveLLMProviderID(ref string) string {
	spec, err := lookupResource("llm-providers")
	if err != nil {
		die(err)
	}
	return resolveResourceID(spec, ref)
}

func init() {
	for _, c := range []*cobra.Command{llmProvidersCreateCmd, llmProvidersUpdateCmd} {
		c.Flags().StringVarP(&crudFile, "file", "f", "", "JSON file body")
		c.Flags().StringVarP(&crudData, "data", "d", "", "JSON body string")
	}
	llmProvidersDeleteCmd.Flags().BoolVarP(&crudYes, "yes", "y", false, "Skip confirmation")
}
