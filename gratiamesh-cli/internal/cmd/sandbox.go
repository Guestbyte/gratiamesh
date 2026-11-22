package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

var sandboxCmd = &cobra.Command{
	Use:   "sandbox",
	Short: "Manage MCP sandboxes (publish, deploy, stop, logs, test)",
}

func resolveSandboxID(ref string) string {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/sandboxes", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw)
	m, err := findByNameOrID(items, []string{"name"}, ref)
	if err != nil {
		die(err)
	}
	id := field(m, "id")
	if id == "" {
		dief("sandbox %q has no id", ref)
	}
	return id
}

func resolveCommandID(sandboxID, ref string) string {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/sandboxes/"+sandboxID+"/commands", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "commands", "items")
	m, err := findByNameOrID(items, []string{"name"}, ref)
	if err != nil {
		die(err)
	}
	id := field(m, "id")
	if id == "" {
		dief("command %q has no id", ref)
	}
	return id
}

var sandboxListCmd = &cobra.Command{
	Use:   "list",
	Short: "List sandboxes",
	Run: func(cmd *cobra.Command, args []string) {
		getCmd.Run(cmd, []string{"sandboxes"})
	},
}

var sandboxPublishCmd = &cobra.Command{
	Use:   "publish NAME|ID",
	Short: "Publish sandbox snapshot for MCP pods",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/sandboxes/"+id+"/publish", nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Published sandbox", args[0], "("+shortID(id)+")")
		if stringsEqualFoldJSON(outputFmt) {
			printValue(out)
		}
	},
}

var sandboxDeployCmd = &cobra.Command{
	Use:   "deploy NAME|ID",
	Short: "Deploy or update MCP runner in Kubernetes",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/sandboxes/"+id+"/deploy", nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Deployed sandbox", args[0])
		printValue(out)
	},
}

var sandboxStopCmd = &cobra.Command{
	Use:   "stop NAME|ID",
	Short: "Scale sandbox deployment to zero",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/sandboxes/"+id+"/stop", nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Stopped sandbox", args[0])
		if out != nil {
			printValue(out)
		}
	},
}

var sandboxRestartCmd = &cobra.Command{
	Use:   "restart NAME|ID",
	Short: "Rollout restart sandbox pods",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/sandboxes/"+id+"/restart", nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Restarted sandbox", args[0])
	},
}

var sandboxLogsTail int64

var sandboxLogsCmd = &cobra.Command{
	Use:   "logs NAME|ID",
	Short: "Tail sandbox pod logs",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		path := "/api/v1/sandboxes/" + id + "/logs"
		if sandboxLogsTail > 0 {
			path += "?tail=" + strconv.FormatInt(sandboxLogsTail, 10)
		}
		c := newClient()
		resp, err := c.Do(context.Background(), http.MethodGet, path, nil)
		if err != nil {
			die(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		if resp.StatusCode >= 400 {
			dief("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
		}
		var out map[string]any
		if json.Unmarshal(raw, &out) == nil {
			if logs, ok := out["logs"].(string); ok {
				fmt.Print(logs)
				return
			}
			printValue(out)
			return
		}
		fmt.Print(string(raw))
	},
}

var (
	sandboxTestArgs string
)

var sandboxTestCmd = &cobra.Command{
	Use:   "test SANDBOX COMMAND",
	Short: "Invoke a sandbox command via MCP test endpoint",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		sbID := resolveSandboxID(args[0])
		cmdID := resolveCommandID(sbID, args[1])
		var arguments any
		if sandboxTestArgs == "" {
			arguments = map[string]any{}
		} else if err := json.Unmarshal([]byte(sandboxTestArgs), &arguments); err != nil {
			dief("invalid --args JSON: %v", err)
		}
		body := map[string]any{"arguments": arguments}
		c := newClient()
		var out any
		path := "/api/v1/sandboxes/" + sbID + "/commands/" + cmdID + "/test"
		if err := c.JSON(context.Background(), http.MethodPost, path, body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var sandboxCommandsCmd = &cobra.Command{
	Use:   "commands NAME|ID",
	Short: "List commands for a sandbox",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		c := newClient()
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/sandboxes/"+id+"/commands", &raw); err != nil {
			die(err)
		}
		items := normalizeList(raw, "commands", "items")
		headers := []string{"ID", "Name", "Timeout", "Enabled"}
		var rows [][]string
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			rows = append(rows, []string{
				shortID(field(m, "id")),
				field(m, "name"),
				field(m, "executionTimeoutSec", "execution_timeout_sec"),
				field(m, "enabled"),
			})
		}
		printTableOrJSON(headers, rows, raw)
	},
}

func stringsEqualFoldJSON(s string) bool {
	return s == "json" || s == "yaml"
}

var (
	sandboxRuntimeKind  string
	sandboxRuntimeName  string
	sandboxRuntimeInput string
)

var sandboxRuntimeCmd = &cobra.Command{
	Use:   "runtime",
	Short: "Sandbox runtime helpers allowlist / test",
}

var sandboxRuntimeGetCmd = &cobra.Command{
	Use:   "get NAME|ID",
	Short: "Show runtime allowlist and sb_* status",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), "/api/v1/sandboxes/"+id+"/runtime", &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var sandboxRuntimeSetCmd = &cobra.Command{
	Use:   "set NAME|ID",
	Short: "Set runtime allowlist via JSON on stdin or --agents/--tools/--llms flags later; body: {agents,tools,llms}",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		dec := json.NewDecoder(cmd.InOrStdin())
		var body map[string]any
		if err := dec.Decode(&body); err != nil {
			dief("read allowlist JSON: %v", err)
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPut, "/api/v1/sandboxes/"+id+"/runtime", body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var sandboxRuntimeTestCmd = &cobra.Command{
	Use:   "test NAME|ID",
	Short: "Admin test of call_agent|call_tool|call_model",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveSandboxID(args[0])
		if strings.TrimSpace(sandboxRuntimeName) == "" {
			dief("--name is required")
		}
		var input any
		if err := json.Unmarshal([]byte(sandboxRuntimeInput), &input); err != nil {
			dief("invalid --input JSON: %v", err)
		}
		body := map[string]any{
			"kind":  sandboxRuntimeKind,
			"name":  sandboxRuntimeName,
			"input": input,
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/sandboxes/"+id+"/runtime/test", body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

func init() {
	rootCmd.AddCommand(sandboxCmd)
	sandboxCmd.AddCommand(sandboxListCmd)
	sandboxCmd.AddCommand(sandboxPublishCmd)
	sandboxCmd.AddCommand(sandboxDeployCmd)
	sandboxCmd.AddCommand(sandboxStopCmd)
	sandboxCmd.AddCommand(sandboxRestartCmd)
	sandboxCmd.AddCommand(sandboxLogsCmd)
	sandboxCmd.AddCommand(sandboxTestCmd)
	sandboxCmd.AddCommand(sandboxCommandsCmd)
	sandboxCmd.AddCommand(sandboxRuntimeCmd)
	sandboxRuntimeCmd.AddCommand(sandboxRuntimeGetCmd)
	sandboxRuntimeCmd.AddCommand(sandboxRuntimeSetCmd)
	sandboxRuntimeCmd.AddCommand(sandboxRuntimeTestCmd)
	sandboxLogsCmd.Flags().Int64Var(&sandboxLogsTail, "tail", 200, "Number of log lines")
	sandboxTestCmd.Flags().StringVar(&sandboxTestArgs, "args", "{}", "JSON arguments for the command")
	sandboxRuntimeTestCmd.Flags().StringVar(&sandboxRuntimeKind, "kind", "model", "agent|tool|model")
	sandboxRuntimeTestCmd.Flags().StringVar(&sandboxRuntimeName, "name", "", "Resource name")
	sandboxRuntimeTestCmd.Flags().StringVar(&sandboxRuntimeInput, "input", `""`, "JSON input")
}
