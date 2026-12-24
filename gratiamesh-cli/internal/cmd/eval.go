package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var (
	evalSuiteFilter   string
	evalStatusFilter  string
	evalWait          bool
	evalWaitTimeout   time.Duration
	evalLimit         int
	evalMaxCycles     int
	evalResearcherLLM string
	evalAcceptPrompt  string
	evalAcceptCycle   = -1
	evalAcceptForce   bool
	evalRunAsUser     string
)

var evalCmd = &cobra.Command{
	Use:   "eval",
	Short: "Evaluation datasets, suites, and runs",
}

var evalDatasetsCmd = &cobra.Command{
	Use:   "datasets",
	Short: "Eval datasets",
}

var evalSuitesCmd = &cobra.Command{
	Use:   "suites",
	Short: "Eval suites",
}

var evalRunsCmd = &cobra.Command{
	Use:   "runs",
	Short: "Eval runs",
}

func resolveEvalSuiteID(ref string) string {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/eval/suites?limit=200&offset=0", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items")
	m, err := findByNameOrID(items, []string{"name"}, ref)
	if err != nil {
		die(err)
	}
	id := field(m, "id")
	if id == "" {
		dief("suite %q has no id", ref)
	}
	return id
}

func resolveEvalDatasetID(ref string) string {
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/eval/datasets?limit=200&offset=0", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items")
	m, err := findByNameOrID(items, []string{"name"}, ref)
	if err != nil {
		die(err)
	}
	id := field(m, "id")
	if id == "" {
		dief("dataset %q has no id", ref)
	}
	return id
}

func resolveEvalRunID(ref string) string {
	ref = strings.TrimSpace(ref)
	if len(ref) == 36 {
		return ref
	}
	c := newClient()
	var raw any
	if err := c.GetJSON(context.Background(), "/api/v1/eval/runs?limit=100&offset=0", &raw); err != nil {
		die(err)
	}
	items := normalizeList(raw, "items")
	m, err := findByNameOrID(items, []string{"id"}, ref)
	if err != nil {
		die(err)
	}
	id := field(m, "id")
	if id == "" {
		dief("run %q not found", ref)
	}
	return id
}

var evalDatasetsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List eval datasets",
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/datasets?limit=100&offset=0", &raw); err != nil {
			die(err)
		}
		items := normalizeList(raw, "items")
		headers := []string{"ID", "Name", "Updated"}
		var rows [][]string
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			rows = append(rows, []string{
				shortID(field(m, "id")),
				truncate(field(m, "name"), 36),
				formatTime(field(m, "updated_at")),
			})
		}
		printTableOrJSON(headers, rows, raw)
	},
}

var evalDatasetsGetCmd = &cobra.Command{
	Use:   "get NAME|ID",
	Short: "Get eval dataset with versions",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalDatasetID(args[0])
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/datasets/"+id, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var evalDatasetsTemplateCmd = &cobra.Command{
	Use:   "template",
	Short: "Download dataset import template (prints to stdout)",
	Run: func(cmd *cobra.Command, args []string) {
		format, _ := cmd.Flags().GetString("format")
		if format == "" {
			format = "csv"
		}
		c := newClient()
		resp, err := c.Do(context.Background(), http.MethodGet, "/api/v1/eval/datasets/template?format="+url.QueryEscape(format), nil)
		if err != nil {
			die(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			die(err)
		}
		if resp.StatusCode >= 400 {
			die(fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
		}
		fmt.Print(string(body))
	},
}

var evalDatasetsExportCmd = &cobra.Command{
	Use:   "export DATASET VERSION",
	Short: "Export a published dataset version as CSV or JSONL (stdout)",
	Args:  cobra.ExactArgs(2),
	Run: func(cmd *cobra.Command, args []string) {
		format, _ := cmd.Flags().GetString("format")
		if format == "" {
			format = "csv"
		}
		dsID := resolveEvalDatasetID(args[0])
		verRef := strings.TrimSpace(args[1])
		c := newClient()
		var detail map[string]any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/datasets/"+dsID, &detail); err != nil {
			die(err)
		}
		verID := ""
		versions, _ := detail["versions"].([]any)
		for _, it := range versions {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			id := field(m, "id")
			v := field(m, "version")
			if id == verRef || shortID(id) == verRef || v == verRef || "v"+v == verRef {
				verID = id
				break
			}
		}
		if verID == "" && len(verRef) == 36 {
			verID = verRef
		}
		if verID == "" {
			dief("version %q not found on dataset", args[1])
		}
		path := "/api/v1/eval/datasets/" + dsID + "/versions/" + verID + "/export?format=" + url.QueryEscape(format)
		resp, err := c.Do(context.Background(), http.MethodGet, path, nil)
		if err != nil {
			die(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			die(err)
		}
		if resp.StatusCode >= 400 {
			die(fmt.Errorf("HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body))))
		}
		fmt.Print(string(body))
	},
}

var evalSuitesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List eval suites",
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/suites?limit=100&offset=0", &raw); err != nil {
			die(err)
		}
		items := normalizeList(raw, "items")
		headers := []string{"ID", "Name", "Schedule", "Updated"}
		var rows [][]string
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			sched := "off"
			if asString(m["schedule_enabled"]) == "true" || m["schedule_enabled"] == true {
				sched = field(m, "schedule_cron")
				if sched == "" {
					sched = "on"
				}
			}
			rows = append(rows, []string{
				shortID(field(m, "id")),
				truncate(field(m, "name"), 36),
				sched,
				formatTime(field(m, "updated_at")),
			})
		}
		printTableOrJSON(headers, rows, raw)
	},
}

var evalSuitesGetCmd = &cobra.Command{
	Use:   "get NAME|ID",
	Short: "Get eval suite",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalSuiteID(args[0])
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/suites/"+id, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var evalSuitesRunCmd = &cobra.Command{
	Use:   "run NAME|ID",
	Short: "Start an eval suite run (optional --wait)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalSuiteID(args[0])
		c := newClient()
		var out map[string]any
		var body any
		if evalRunAsUser != "" {
			uid, err := resolveUserID(evalRunAsUser)
			if err != nil {
				die(err)
			}
			body = map[string]any{"run_as_user_id": uid}
		}
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/eval/suites/"+id+"/run", body, &out); err != nil {
			die(err)
		}
		runID := field(out, "id")
		fmt.Println("Eval run queued", shortID(runID))
		printValue(out)
		if !evalWait {
			return
		}
		if runID == "" {
			dief("run response missing id")
		}
		fmt.Println("Waiting for run to finish...")
		err := c.PollUntil(context.Background(), "/api/v1/eval/runs/"+runID+"/progress", 3*time.Second, evalWaitTimeout, func(body []byte) bool {
			var prog map[string]any
			if json.Unmarshal(body, &prog) != nil {
				return false
			}
			st := field(prog, "status")
			if st == "completed" || st == "failed" || st == "cancelled" {
				done := field(prog, "results_count")
				total := field(prog, "dataset_row_count")
				fmt.Fprintf(cmd.ErrOrStderr(), "progress: %s/%s status=%s\n", done, total, st)
				return true
			}
			done := field(prog, "results_count")
			total := field(prog, "dataset_row_count")
			pass := field(prog, "passed_count")
			fail := field(prog, "failed_count")
			fmt.Fprintf(cmd.ErrOrStderr(), "progress: %s/%s pass=%s fail=%s status=%s\n", done, total, pass, fail, st)
			return false
		})
		if err != nil {
			die(err)
		}
		var final map[string]any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/runs/"+runID, &final); err != nil {
			die(err)
		}
		printValue(final)
		enforceEvalRunCI(cmd, final)
	},
}

var evalSuitesScheduleCmd = &cobra.Command{
	Use:   "schedule NAME|ID",
	Short: "Enable/disable suite schedule (--enable/--disable --cron 7d)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		enable, _ := cmd.Flags().GetBool("enable")
		disable, _ := cmd.Flags().GetBool("disable")
		cron, _ := cmd.Flags().GetString("cron")
		if enable == disable {
			dief("specify exactly one of --enable or --disable")
		}
		if enable && cron == "" {
			cron = "7d"
		}
		id := resolveEvalSuiteID(args[0])
		c := newClient()
		body := map[string]any{
			"enabled":       enable,
			"schedule_cron": cron,
		}
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/eval/suites/"+id+"/schedule", body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var evalRunsListCmd = &cobra.Command{
	Use:   "list",
	Short: "List eval runs",
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		qs := url.Values{}
		qs.Set("limit", fmt.Sprintf("%d", evalLimit))
		qs.Set("offset", "0")
		if evalSuiteFilter != "" {
			qs.Set("suite_id", resolveEvalSuiteID(evalSuiteFilter))
		}
		if evalStatusFilter != "" {
			qs.Set("status", evalStatusFilter)
		}
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/runs?"+qs.Encode(), &raw); err != nil {
			die(err)
		}
		items := normalizeList(raw, "items")
		headers := []string{"ID", "Suite", "Status", "Tokens", "RunAs", "Created"}
		var rows [][]string
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			rows = append(rows, []string{
				shortID(field(m, "id")),
				shortID(field(m, "suite_id")),
				field(m, "status"),
				field(m, "total_tokens"),
				shortID(field(m, "run_as_user_id")),
				formatTime(field(m, "created_at")),
			})
		}
		printTableOrJSON(headers, rows, raw)
	},
}

var evalRunsGetCmd = &cobra.Command{
	Use:   "get ID",
	Short: "Get eval run",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalRunID(args[0])
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/runs/"+id, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var evalRunsProgressCmd = &cobra.Command{
	Use:   "progress ID",
	Short: "Show eval run progress",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalRunID(args[0])
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/runs/"+id+"/progress", &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var evalRunsResultsCmd = &cobra.Command{
	Use:   "results ID",
	Short: "List per-case results for an eval run",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalRunID(args[0])
		c := newClient()
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/runs/"+id+"/results?limit=200&offset=0", &raw); err != nil {
			die(err)
		}
		items := normalizeList(raw, "items")
		headers := []string{"Passed", "Tokens", "Latency", "Error"}
		var rows [][]string
		for _, it := range items {
			m, ok := it.(map[string]any)
			if !ok {
				continue
			}
			pass := "fail"
			if m["passed"] == true || asString(m["passed"]) == "true" {
				pass = "pass"
			}
			lat := field(m, "latency_ms")
			if lat != "" {
				lat += "ms"
			}
			rows = append(rows, []string{
				pass,
				field(m, "tokens"),
				lat,
				truncate(field(m, "error"), 40),
			})
		}
		printTableOrJSON(headers, rows, raw)
	},
}

var evalRunsReportCmd = &cobra.Command{
	Use:   "report ID",
	Short: "Download eval run PDF report",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalRunID(args[0])
		c := newClient()
		resp, err := c.Do(context.Background(), http.MethodGet, "/api/v1/eval/runs/"+id+"/report.pdf", nil)
		if err != nil {
			die(err)
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(resp.Body)
		if err != nil {
			die(err)
		}
		if resp.StatusCode >= 300 {
			die(fmt.Errorf("report.pdf: HTTP %d: %s", resp.StatusCode, truncate(string(body), 200)))
		}
		outPath := evalReportOut
		if outPath == "" {
			outPath = "eval-run-" + shortID(id) + ".pdf"
		}
		if err := os.WriteFile(outPath, body, 0o644); err != nil {
			die(err)
		}
		fmt.Printf("Wrote %s (%d bytes)\n", outPath, len(body))
	},
}

var evalReportOut string

var evalRunsCancelCmd = &cobra.Command{
	Use:   "cancel ID",
	Short: "Cancel a pending or running eval run",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalRunID(args[0])
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/eval/runs/"+id+"/cancel", nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Cancelled eval run", shortID(id))
		printValue(out)
	},
}

var evalRunsWaitCmd = &cobra.Command{
	Use:   "wait ID",
	Short: "Poll progress until the eval run finishes",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		id := resolveEvalRunID(args[0])
		c := newClient()
		err := c.PollUntil(context.Background(), "/api/v1/eval/runs/"+id+"/progress", 3*time.Second, evalWaitTimeout, func(body []byte) bool {
			var prog map[string]any
			if json.Unmarshal(body, &prog) != nil {
				return false
			}
			st := field(prog, "status")
			done := field(prog, "results_count")
			total := field(prog, "dataset_row_count")
			fmt.Fprintf(cmd.ErrOrStderr(), "progress: %s/%s status=%s\n", done, total, st)
			return st == "completed" || st == "failed" || st == "cancelled"
		})
		if err != nil {
			die(err)
		}
		var final map[string]any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/runs/"+id, &final); err != nil {
			die(err)
		}
		printValue(final)
		enforceEvalRunCI(cmd, final)
	},
}

var evalPromptImproveCmd = &cobra.Command{
	Use:   "prompt-improve",
	Short: "Eval-driven system prompt auto-improve (does not mutate agents)",
}

var evalPromptImproveStartCmd = &cobra.Command{
	Use:   "start SUITE",
	Short: "Start prompt-improve for a suite (NAME|ID)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		suiteID := resolveEvalSuiteID(args[0])
		body := map[string]any{"max_cycles": evalMaxCycles}
		if strings.TrimSpace(evalResearcherLLM) != "" {
			body["researcher_llm_id"] = strings.TrimSpace(evalResearcherLLM)
		}
		var out map[string]any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/eval/suites/"+suiteID+"/prompt-improve", body, &out); err != nil {
			die(err)
		}
		id := field(out, "id")
		fmt.Println("Prompt-improve queued", shortID(id), "(agent not mutated)")
		printValue(out)
		if !evalWait {
			return
		}
		if id == "" {
			dief("response missing id")
		}
		fmt.Println("Waiting for prompt-improve to finish...")
		err := c.PollUntil(context.Background(), "/api/v1/eval/prompt-improve/"+id, 3*time.Second, evalWaitTimeout, func(body []byte) bool {
			var prog map[string]any
			if json.Unmarshal(body, &prog) != nil {
				return false
			}
			st := field(prog, "status")
			fmt.Fprintf(cmd.ErrOrStderr(), "prompt-improve: status=%s best_pass_rate=%s\n",
				st, field(prog, "best_pass_rate"))
			return st == "completed" || st == "failed" || st == "cancelled"
		})
		if err != nil {
			die(err)
		}
		var final any
		_ = c.GetJSON(context.Background(), "/api/v1/eval/prompt-improve/"+id, &final)
		printValue(final)
	},
}

var evalPromptImproveListCmd = &cobra.Command{
	Use:   "list",
	Short: "List prompt-improve jobs",
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		q := url.Values{}
		q.Set("limit", fmt.Sprintf("%d", evalLimit))
		if evalSuiteFilter != "" {
			q.Set("suite_id", resolveEvalSuiteID(evalSuiteFilter))
		}
		if evalStatusFilter != "" {
			q.Set("status", evalStatusFilter)
		}
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/prompt-improve?"+q.Encode(), &raw); err != nil {
			die(err)
		}
		printValue(raw)
	},
}

var evalPromptImproveGetCmd = &cobra.Command{
	Use:   "get ID",
	Short: "Get prompt-improve job",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var raw any
		if err := c.GetJSON(context.Background(), "/api/v1/eval/prompt-improve/"+strings.TrimSpace(args[0]), &raw); err != nil {
			die(err)
		}
		printValue(raw)
	},
}

var evalPromptImproveCancelCmd = &cobra.Command{
	Use:   "cancel ID",
	Short: "Cancel a prompt-improve job",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var raw map[string]any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/eval/prompt-improve/"+strings.TrimSpace(args[0])+"/cancel", map[string]any{}, &raw); err != nil {
			die(err)
		}
		printValue(raw)
	},
}

var evalPromptImproveAcceptCmd = &cobra.Command{
	Use:   "accept ID",
	Short: "Apply best_prompt to the suite target agent (or LLM overrides)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		body := map[string]any{}
		if strings.TrimSpace(evalAcceptPrompt) != "" {
			body["prompt"] = strings.TrimSpace(evalAcceptPrompt)
		}
		if evalAcceptCycle >= 0 {
			body["cycle_index"] = evalAcceptCycle
		}
		if evalAcceptForce {
			body["force"] = true
		}
		var raw map[string]any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/eval/prompt-improve/"+strings.TrimSpace(args[0])+"/accept", body, &raw); err != nil {
			die(err)
		}
		if raw["hard_gate_override"] == true {
			fmt.Println("Prompt accepted with hard-gate override (audited)")
		} else {
			fmt.Println("Prompt accepted and applied to target")
		}
		printValue(raw)
	},
}

func init() {
	rootCmd.AddCommand(evalCmd)
	evalCmd.AddCommand(evalDatasetsCmd)
	evalCmd.AddCommand(evalSuitesCmd)
	evalCmd.AddCommand(evalRunsCmd)
	evalCmd.AddCommand(evalPromptImproveCmd)

	evalDatasetsCmd.AddCommand(evalDatasetsListCmd)
	evalDatasetsCmd.AddCommand(evalDatasetsGetCmd)
	evalDatasetsCmd.AddCommand(evalDatasetsTemplateCmd)
	evalDatasetsCmd.AddCommand(evalDatasetsExportCmd)
	evalDatasetsTemplateCmd.Flags().String("format", "csv", "Template format: csv|jsonl")
	evalDatasetsExportCmd.Flags().String("format", "csv", "Export format: csv|jsonl")

	evalSuitesCmd.AddCommand(evalSuitesListCmd)
	evalSuitesCmd.AddCommand(evalSuitesGetCmd)
	evalSuitesCmd.AddCommand(evalSuitesRunCmd)
	evalSuitesCmd.AddCommand(evalSuitesScheduleCmd)
	evalSuitesRunCmd.Flags().StringVar(&evalRunAsUser, "run-as-user", "", "Run as this user (UUID or email) to evaluate their effective data access")
	evalSuitesRunCmd.Flags().BoolVar(&evalWait, "wait", false, "Wait until the run reaches a terminal status")
	evalSuitesRunCmd.Flags().DurationVar(&evalWaitTimeout, "timeout", 30*time.Minute, "Timeout for --wait / wait")
	evalSuitesRunCmd.Flags().BoolVar(&evalFailOnRegression, "fail-on-regression", false, "With --wait: exit 1 if comparison.regression is true")
	evalSuitesRunCmd.Flags().Float64Var(&evalMinPassRate, "min-pass-rate", -1, "With --wait: exit 1 if summary.pass_rate is below this (0-1); -1 disables")
	evalSuitesScheduleCmd.Flags().Bool("enable", false, "Enable schedule")
	evalSuitesScheduleCmd.Flags().Bool("disable", false, "Disable schedule")
	evalSuitesScheduleCmd.Flags().String("cron", "7d", "Day preset: 1d|2d|3d|7d|14d|30d")

	evalRunsCmd.AddCommand(evalRunsListCmd)
	evalRunsCmd.AddCommand(evalRunsGetCmd)
	evalRunsCmd.AddCommand(evalRunsProgressCmd)
	evalRunsCmd.AddCommand(evalRunsResultsCmd)
	evalRunsCmd.AddCommand(evalRunsReportCmd)
	evalRunsCmd.AddCommand(evalRunsCancelCmd)
	evalRunsCmd.AddCommand(evalRunsWaitCmd)
	evalRunsListCmd.Flags().StringVar(&evalSuiteFilter, "suite", "", "Filter by suite NAME|ID")
	evalRunsListCmd.Flags().StringVar(&evalStatusFilter, "status", "", "Filter by status")
	evalRunsListCmd.Flags().IntVar(&evalLimit, "limit", 50, "Page size")
	evalRunsReportCmd.Flags().StringVar(&evalReportOut, "out", "", "Output PDF path (default: eval-run-<id>.pdf)")
	evalRunsWaitCmd.Flags().DurationVar(&evalWaitTimeout, "timeout", 30*time.Minute, "Timeout")
	evalRunsWaitCmd.Flags().BoolVar(&evalFailOnRegression, "fail-on-regression", false, "Exit 1 if comparison.regression is true")
	evalRunsWaitCmd.Flags().Float64Var(&evalMinPassRate, "min-pass-rate", -1, "Exit 1 if summary.pass_rate is below this (0-1); -1 disables")

	evalPromptImproveCmd.AddCommand(evalPromptImproveStartCmd)
	evalPromptImproveCmd.AddCommand(evalPromptImproveListCmd)
	evalPromptImproveCmd.AddCommand(evalPromptImproveGetCmd)
	evalPromptImproveCmd.AddCommand(evalPromptImproveCancelCmd)
	evalPromptImproveCmd.AddCommand(evalPromptImproveAcceptCmd)
	evalPromptImproveStartCmd.Flags().IntVar(&evalMaxCycles, "cycles", 3, "Improve cycles (1-8)")
	evalPromptImproveStartCmd.Flags().StringVar(&evalResearcherLLM, "researcher-llm", "", "Researcher LLM UUID (optional)")
	evalPromptImproveStartCmd.Flags().BoolVar(&evalWait, "wait", false, "Wait until the job finishes")
	evalPromptImproveStartCmd.Flags().DurationVar(&evalWaitTimeout, "timeout", 60*time.Minute, "Timeout for --wait")
	evalPromptImproveListCmd.Flags().StringVar(&evalSuiteFilter, "suite", "", "Filter by suite NAME|ID")
	evalPromptImproveListCmd.Flags().StringVar(&evalStatusFilter, "status", "", "Filter by status")
	evalPromptImproveListCmd.Flags().IntVar(&evalLimit, "limit", 50, "Page size")
	evalPromptImproveAcceptCmd.Flags().StringVar(&evalAcceptPrompt, "prompt", "", "Override prompt to apply (default: best_prompt)")
	evalPromptImproveAcceptCmd.Flags().IntVar(&evalAcceptCycle, "cycle", -1, "Apply proposed_prompt from cycle index (-1 = best_prompt)")
	evalPromptImproveAcceptCmd.Flags().BoolVar(&evalAcceptForce, "force", false, "Override eval hard gate (audited)")
}
