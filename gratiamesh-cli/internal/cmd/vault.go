package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"syscall"

	"golang.org/x/term"

	"github.com/spf13/cobra"
)

var vaultCmd = &cobra.Command{
	Use:   "vault",
	Short: "Manage Vault secrets (metadata only; values never printed)",
}

func resolveVaultSecretID(ref string) string {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/vault/secrets", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items", "secrets", "data")
	m, err := findByNameOrID(items, []string{"name", "Name"}, ref)
	if err != nil {
		die(err)
	}
	id := field(m, "id", "ID")
	if id == "" {
		dief("vault secret %q has no id", ref)
	}
	return id
}

// readVaultValue loads plaintext from exactly one of --value-file / --value-env / --prompt.
// Never accepts --value argv. Caller must zero/discard after POST.
func readVaultValue(cmd *cobra.Command) []byte {
	filePath, _ := cmd.Flags().GetString("value-file")
	envName, _ := cmd.Flags().GetString("value-env")
	prompt, _ := cmd.Flags().GetBool("prompt")
	stripNL, _ := cmd.Flags().GetBool("strip-final-newline")

	n := 0
	if filePath != "" {
		n++
	}
	if envName != "" {
		n++
	}
	if prompt {
		n++
	}
	if n != 1 {
		dief("exactly one of --value-file, --value-env, or --prompt is required (no --value argv)")
	}

	var raw []byte
	var err error
	switch {
	case filePath != "":
		if filePath == "-" {
			st, _ := os.Stdin.Stat()
			if st != nil && (st.Mode()&os.ModeCharDevice) != 0 {
				dief("refusing TTY stdin for --value-file -; use --prompt")
			}
			raw, err = io.ReadAll(io.LimitReader(os.Stdin, 64*1024+1))
		} else {
			fi, ferr := os.Stat(filePath)
			if ferr != nil {
				die(ferr)
			}
			if fi.Mode().Perm()&0o044 != 0 {
				fmt.Fprintln(os.Stderr, "warning: value file is group/world-readable")
			}
			f, ferr := os.Open(filePath)
			if ferr != nil {
				die(ferr)
			}
			defer f.Close()
			raw, err = io.ReadAll(io.LimitReader(f, 64*1024+1))
		}
		if err != nil {
			die(err)
		}
		if len(raw) > 64*1024 {
			dief("value exceeds 64 KiB")
		}
	case envName != "":
		v, ok := os.LookupEnv(envName)
		if !ok {
			dief("environment variable %q is not set", envName)
		}
		raw = []byte(v)
		fmt.Fprintln(os.Stderr, "warning: --value-env is convenient but less isolated (child processes may inherit it)")
	case prompt:
		fmt.Fprint(os.Stderr, "Secret value: ")
		b, err := term.ReadPassword(int(syscall.Stdin))
		fmt.Fprintln(os.Stderr)
		if err != nil {
			die(err)
		}
		raw = b
	}
	if stripNL && len(raw) > 0 && raw[len(raw)-1] == '\n' {
		raw = raw[:len(raw)-1]
		if len(raw) > 0 && raw[len(raw)-1] == '\r' {
			raw = raw[:len(raw)-1]
		}
	}
	if len(raw) == 0 {
		dief("value is empty")
	}
	return raw
}

func addValueIntakeFlags(cmd *cobra.Command) {
	cmd.Flags().String("value-file", "", "Read secret value from file (use - for non-TTY stdin)")
	cmd.Flags().String("value-env", "", "Read secret value from environment variable")
	cmd.Flags().Bool("prompt", false, "Prompt for secret value (hidden input)")
	cmd.Flags().Bool("strip-final-newline", false, "Strip a single trailing newline from the value")
}

var vaultListCmd = &cobra.Command{
	Use:   "list",
	Short: "List vault secrets (metadata only)",
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/vault/secrets", &raw); err != nil {
			die(err)
		}
		items := normalizeList(raw, "items", "secrets", "data")
		rows := make([][]string, 0, len(items))
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			rows = append(rows, []string{
				shortID(field(m, "id")),
				field(m, "name"),
				field(m, "credential_type", "credentialType"),
				field(m, "status"),
				field(m, "binding_count", "bindingCount"),
			})
		}
		printTableOrJSON([]string{"ID", "NAME", "TYPE", "STATUS", "BINDINGS"}, rows, raw)
	},
}

var vaultGetCmd = &cobra.Command{
	Use:   "get NAME|ID",
	Short: "Get vault secret metadata + bindings",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveVaultSecretID(args[0])
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), "/api/v1/vault/secrets/"+id, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var vaultCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a vault secret (value via --value-file|--value-env|--prompt)",
	Run: func(cmd *cobra.Command, args []string) {
		name, _ := cmd.Flags().GetString("name")
		display, _ := cmd.Flags().GetString("display-name")
		credType, _ := cmd.Flags().GetString("type")
		if strings.TrimSpace(name) == "" {
			dief("--name required")
		}
		if strings.TrimSpace(credType) == "" {
			credType = "bearer"
		}
		value := readVaultValue(cmd)
		body := map[string]any{
			"name":            name,
			"display_name":    display,
			"credential_type": credType,
			"value":           string(value),
		}
		for i := range value {
			value[i] = 0
		}
		c := newClient()
		var out map[string]any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/vault/secrets", body, &out); err != nil {
			die(err)
		}
		delete(out, "value")
		printValue(out)
	},
}

var vaultRotateCmd = &cobra.Command{
	Use:   "rotate NAME|ID",
	Short: "Rotate vault secret value (via --value-file|--value-env|--prompt)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveVaultSecretID(args[0])
		value := readVaultValue(cmd)
		body := map[string]any{"value": string(value)}
		for i := range value {
			value[i] = 0
		}
		c := newClient()
		var out map[string]any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/vault/secrets/"+id+"/rotate", body, &out); err != nil {
			die(err)
		}
		delete(out, "value")
		printValue(out)
	},
}

var vaultBindCmd = &cobra.Command{
	Use:   "bind NAME|ID",
	Short: "Bind a vault secret to a consumer",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveVaultSecretID(args[0])
		kind, _ := cmd.Flags().GetString("consumer-kind")
		consumerID, _ := cmd.Flags().GetString("consumer-id")
		purpose, _ := cmd.Flags().GetString("purpose")
		alias, _ := cmd.Flags().GetString("alias")
		origin, _ := cmd.Flags().GetStringSlice("origin")
		method, _ := cmd.Flags().GetStringSlice("method")
		pathPrefix, _ := cmd.Flags().GetStringSlice("path-prefix")
		if kind == "" || consumerID == "" || purpose == "" {
			dief("--consumer-kind, --consumer-id, and --purpose are required")
		}
		body := map[string]any{
			"consumer_kind": kind,
			"consumer_id":   consumerID,
			"purpose":       purpose,
			"alias":         alias,
		}
		if purpose == "http_outbound" {
			if len(origin) == 0 || len(method) == 0 || len(pathPrefix) == 0 {
				dief("http_outbound requires --origin, --method, and --path-prefix")
			}
			body["destination"] = map[string]any{
				"origins":       origin,
				"methods":       method,
				"path_prefixes": pathPrefix,
			}
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/vault/secrets/"+id+"/bindings", body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var vaultUnbindCmd = &cobra.Command{
	Use:   "unbind BINDING_ID",
	Short: "Remove a vault secret binding",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodDelete, "/api/v1/vault/bindings/"+args[0], nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Unbound", shortID(args[0]))
		if out != nil {
			printValue(out)
		}
	},
}

var vaultDisableCmd = &cobra.Command{
	Use:   "disable NAME|ID",
	Short: "Disable a vault secret (emergency cutoff)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveVaultSecretID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/vault/secrets/"+id+"/disable", nil, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var vaultEnableCmd = &cobra.Command{
	Use:   "enable NAME|ID",
	Short: "Re-enable a vault secret",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveVaultSecretID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/vault/secrets/"+id+"/enable", nil, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var vaultDeleteCmd = &cobra.Command{
	Use:   "delete NAME|ID",
	Short: "Delete a disabled unbound vault secret",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		yes, _ := cmd.Flags().GetBool("yes")
		if !yes {
			dief("--yes required to delete a vault secret")
		}
		id := resolveVaultSecretID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodDelete, "/api/v1/vault/secrets/"+id, nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Deleted", shortID(id))
		if out != nil {
			printValue(out)
		}
	},
}

func init() {
	rootCmd.AddCommand(vaultCmd)
	vaultCmd.AddCommand(vaultListCmd)
	vaultCmd.AddCommand(vaultGetCmd)
	vaultCmd.AddCommand(vaultCreateCmd)
	vaultCmd.AddCommand(vaultRotateCmd)
	vaultCmd.AddCommand(vaultBindCmd)
	vaultCmd.AddCommand(vaultUnbindCmd)
	vaultCmd.AddCommand(vaultDisableCmd)
	vaultCmd.AddCommand(vaultEnableCmd)
	vaultCmd.AddCommand(vaultDeleteCmd)

	vaultCreateCmd.Flags().String("name", "", "Secret name (slug)")
	vaultCreateCmd.Flags().String("display-name", "", "Display name")
	vaultCreateCmd.Flags().String("type", "bearer", "Credential type: bearer|api_key_header|basic_password|opaque")
	addValueIntakeFlags(vaultCreateCmd)
	addValueIntakeFlags(vaultRotateCmd)

	vaultBindCmd.Flags().String("consumer-kind", "", "Consumer kind (sandbox|tool|…)")
	vaultBindCmd.Flags().String("consumer-id", "", "Consumer UUID")
	vaultBindCmd.Flags().String("purpose", "", "Binding purpose")
	vaultBindCmd.Flags().String("alias", "", "Local alias (required for http_outbound)")
	vaultBindCmd.Flags().StringSlice("origin", nil, "Allowed HTTPS origin (repeatable; http_outbound)")
	vaultBindCmd.Flags().StringSlice("method", nil, "Allowed HTTP method (repeatable; http_outbound)")
	vaultBindCmd.Flags().StringSlice("path-prefix", nil, "Allowed path prefix (repeatable; http_outbound)")

	vaultDeleteCmd.Flags().Bool("yes", false, "Confirm delete")
}
