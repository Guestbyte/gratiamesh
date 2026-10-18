package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gratiamesh/cli/internal/client"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Config bundle export / import (admin)",
}

var (
	configExportScopeFile    string
	configExportInclude      string
	configExportSecrets      string
	configExportPassphrase   string
	configExportOut          string
	configExportMirrorDS     string
	configExportMirrorPrefix string
	configExportWait         bool
	configExportTimeout      time.Duration
)

var configExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export config bundle (POST admin/config-exports, download artifact)",
	Run:   runConfigExport,
}

var (
	configImportIn               string
	configImportDryRun           bool
	configImportApply            bool
	configImportPassphrase       string
	configImportReplacementsFile string
)

var configImportCmd = &cobra.Command{
	Use:   "import",
	Short: "Import config bundle (multipart upload; dry-run by default)",
	Run:   runConfigImport,
}

func init() {
	rootCmd.AddCommand(configCmd)
	configCmd.AddCommand(configExportCmd)
	configCmd.AddCommand(configImportCmd)

	configExportCmd.Flags().StringVar(&configExportScopeFile, "scope-file", "", "JSON Scope {include,exclude,filters,include_dependencies}")
	configExportCmd.Flags().StringVar(&configExportInclude, "include", "", "Comma-separated resource types (alternative to --scope-file)")
	configExportCmd.Flags().StringVar(&configExportSecrets, "secrets", "omit", "Secrets mode: omit|encrypted_payload")
	configExportCmd.Flags().StringVar(&configExportPassphrase, "passphrase", "", "Passphrase for encrypted_payload")
	configExportCmd.Flags().StringVar(&configExportOut, "out", "", "Output path (default ./gratia-export.tar.gz[.enc])")
	configExportCmd.Flags().StringVar(&configExportMirrorDS, "mirror-datasource", "", "Optional S3 datasource name/slug for mirror")
	configExportCmd.Flags().StringVar(&configExportMirrorPrefix, "mirror-prefix", "gratiamesh/exports/", "Mirror key prefix")
	configExportCmd.Flags().BoolVar(&configExportWait, "wait", true, "Poll until export completes before download")
	configExportCmd.Flags().DurationVar(&configExportTimeout, "timeout", 5*time.Minute, "Timeout for --wait")

	configImportCmd.Flags().StringVar(&configImportIn, "in", "", "Bundle file path (required)")
	configImportCmd.Flags().BoolVar(&configImportDryRun, "dry-run", true, "Plan only (default true)")
	configImportCmd.Flags().BoolVar(&configImportApply, "apply", false, "Apply import (sets dry_run=false)")
	configImportCmd.Flags().StringVar(&configImportPassphrase, "passphrase", "", "Passphrase for encrypted bundles")
	configImportCmd.Flags().StringVar(&configImportReplacementsFile, "replacements-file", "", "JSON array [{from,to}]")
	_ = configImportCmd.MarkFlagRequired("in")
}

func runConfigExport(cmd *cobra.Command, args []string) {
	secrets := strings.TrimSpace(configExportSecrets)
	if secrets != "omit" && secrets != "encrypted_payload" {
		dief("--secrets must be omit or encrypted_payload")
	}
	if secrets == "encrypted_payload" && strings.TrimSpace(configExportPassphrase) == "" {
		dief("--passphrase required when --secrets=encrypted_payload")
	}
	if configExportScopeFile == "" && strings.TrimSpace(configExportInclude) == "" {
		dief("either --scope-file or --include is required")
	}
	if configExportScopeFile != "" && strings.TrimSpace(configExportInclude) != "" {
		dief("--scope-file and --include are mutually exclusive")
	}

	scope, err := buildExportScope()
	if err != nil {
		die(err)
	}

	outPath := strings.TrimSpace(configExportOut)
	if outPath == "" {
		if secrets == "encrypted_payload" {
			outPath = "./gratia-export.tar.gz.enc"
		} else {
			outPath = "./gratia-export.tar.gz"
		}
	}

	body := map[string]any{
		"scope":        scope,
		"secrets_mode": secrets,
	}
	if secrets == "encrypted_payload" {
		body["passphrase"] = configExportPassphrase
	}
	if ds := strings.TrimSpace(configExportMirrorDS); ds != "" {
		body["destinations"] = map[string]any{
			"mirror": map[string]any{
				"datasource_name": ds,
				"prefix":          configExportMirrorPrefix,
			},
		}
	}

	payload, err := json.Marshal(body)
	if err != nil {
		die(err)
	}

	c := newClient()
	ctx := context.Background()
	resp, err := c.Do(ctx, http.MethodPost, "/api/v1/admin/config-exports", bytes.NewReader(payload))
	if err != nil {
		die(err)
	}
	raw, err := io.ReadAll(resp.Body)
	resp.Body.Close()
	if err != nil {
		die(err)
	}
	if resp.StatusCode >= 400 {
		dief("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}

	var export map[string]any
	if err := json.Unmarshal(raw, &export); err != nil {
		die(fmt.Errorf("decode export response: %w", err))
	}
	id := field(export, "id")
	if id == "" {
		dief("export response missing id")
	}
	status := field(export, "status")
	fmt.Printf("Export %s status=%s (HTTP %d)\n", shortID(id), status, resp.StatusCode)

	switch {
	case resp.StatusCode == http.StatusCreated || status == "completed":
		// Encrypted sync path (201) or already completed.
	case status == "failed":
		dief("export failed: %s", field(export, "error_message", "error"))
	case resp.StatusCode == http.StatusAccepted:
		if !configExportWait {
			printValue(export)
			return
		}
		fmt.Println("Waiting for export to complete...")
		path := "/api/v1/admin/config-exports/" + id
		err := c.PollUntil(ctx, path, 2*time.Second, configExportTimeout, func(body []byte) bool {
			var m map[string]any
			if json.Unmarshal(body, &m) != nil {
				return false
			}
			st := field(m, "status")
			if st == "failed" {
				export = m
				return true
			}
			if st == "completed" {
				export = m
				return true
			}
			return false
		})
		if err != nil {
			die(err)
		}
		status = field(export, "status")
		if status == "failed" {
			dief("export failed: %s", field(export, "error_message", "error"))
		}
		if status != "completed" {
			dief("export ended with unexpected status %q", status)
		}
	default:
		// Unexpected success code with non-terminal status.
		if status != "completed" {
			printValue(export)
			dief("unexpected export status %q (HTTP %d)", status, resp.StatusCode)
		}
	}

	if err := downloadConfigExport(c, ctx, id, outPath); err != nil {
		die(err)
	}
	fmt.Printf("Wrote %s\n", outPath)
	printValue(export)
}

func buildExportScope() (map[string]any, error) {
	if configExportScopeFile != "" {
		data, err := os.ReadFile(configExportScopeFile)
		if err != nil {
			return nil, err
		}
		var scope map[string]any
		if err := json.Unmarshal(data, &scope); err != nil {
			return nil, fmt.Errorf("parse --scope-file: %w", err)
		}
		return scope, nil
	}
	parts := strings.Split(configExportInclude, ",")
	include := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			include = append(include, p)
		}
	}
	if len(include) == 0 {
		return nil, fmt.Errorf("--include is empty")
	}
	return map[string]any{"include": include}, nil
}

func downloadConfigExport(c *client.Client, ctx context.Context, id, outPath string) error {
	resp, err := c.Do(ctx, http.MethodGet, "/api/v1/admin/config-exports/"+id+"/download", nil)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(resp.Body)
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	f, err := os.Create(outPath)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, resp.Body); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	return nil
}

func runConfigImport(cmd *cobra.Command, args []string) {
	if _, err := os.Stat(configImportIn); err != nil {
		die(err)
	}
	if configImportApply && cmd.Flags().Changed("dry-run") && configImportDryRun {
		dief("--apply and --dry-run are mutually exclusive")
	}
	dryRun := configImportDryRun
	if configImportApply {
		dryRun = false
	}

	fields := map[string]string{
		"dry_run": fmt.Sprintf("%t", dryRun),
	}
	if p := strings.TrimSpace(configImportPassphrase); p != "" {
		fields["passphrase"] = p
	}
	if configImportReplacementsFile != "" {
		data, err := os.ReadFile(configImportReplacementsFile)
		if err != nil {
			die(err)
		}
		var reps any
		if err := json.Unmarshal(data, &reps); err != nil {
			die(fmt.Errorf("parse --replacements-file: %w", err))
		}
		// Re-marshal to ensure compact valid JSON for the form field.
		b, err := json.Marshal(reps)
		if err != nil {
			die(err)
		}
		fields["replacements"] = string(b)
	}

	c := newClient()
	raw, code, err := c.UploadFile(context.Background(), "/api/v1/admin/config-imports", "file", configImportIn, fields)
	if err != nil {
		die(err)
	}

	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		fmt.Printf("Import HTTP %d\n", code)
		fmt.Println(string(raw))
		dief("decode import response: %v", err)
	}

	status := field(out, "status")
	if status == "failed" {
		printImportPlanSummary(out)
		dief("import failed: %s", field(out, "error_message", "error"))
	}

	printImportPlanSummary(out)
}

func printImportPlanSummary(out map[string]any) {
	plan, _ := out["plan"].(map[string]any)
	summary := map[string]any{
		"id":      field(out, "id"),
		"status":  field(out, "status"),
		"dry_run": out["dry_run"],
		"applied": out["applied"],
		"create":  sliceLen(plan, "create"),
		"update":  sliceLen(plan, "update"),
		"skip":    sliceLen(plan, "skip"),
	}
	if plan != nil {
		if w, ok := plan["warnings"]; ok && w != nil {
			summary["warnings"] = w
		}
		summary["plan"] = plan
	}
	if em := field(out, "error_message"); em != "" {
		summary["error_message"] = em
	}
	printValue(summary)
}

func sliceLen(m map[string]any, key string) int {
	if m == nil {
		return 0
	}
	arr, ok := m[key].([]any)
	if !ok {
		return 0
	}
	return len(arr)
}
