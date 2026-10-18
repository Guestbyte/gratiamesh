package cmd

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"

	"github.com/gratiamesh/cli/internal/output"
)

var (
	healthWatch         bool
	healthWatchInterval time.Duration
	healthDeep          bool
)

var healthCmd = &cobra.Command{
	Use:   "health",
	Short: "Check server health",
	Run: func(cmd *cobra.Command, args []string) {
		run := func() {
			runHealthOnce()
		}
		if !healthWatch {
			run()
			return
		}
		for {
			run()
			fmt.Fprintln(os.Stderr, "---")
			time.Sleep(healthWatchInterval)
		}
	},
}

func runHealthOnce() {
	c := newClient()
	overall := true

	var healthOut map[string]string
	if err := c.JSON(context.Background(), "GET", "/health", nil, &healthOut); err != nil {
		output.PrintBoolColored("Health", false, err.Error())
		overall = false
	} else {
		output.PrintBoolColored("Health", true, "")
	}

	var readyOut map[string]any
	err := c.JSON(context.Background(), "GET", "/api/v1/ready", nil, &readyOut)
	readyStatus, _ := readyOut["status"].(string)
	if err != nil || readyStatus != "ok" {
		if err != nil {
			output.PrintBoolColored("Ready", false, err.Error())
		} else {
			output.PrintBoolColored("Ready", false, readyStatus)
		}
		overall = false
	} else {
		output.PrintBoolColored("Ready", true, readyStatus)
	}

	var jobsOut map[string]any
	err = c.JSON(context.Background(), "GET", "/api/v1/admin/background-jobs", nil, &jobsOut)
	if err == nil {
		items, _ := jobsOut["jobs"].([]any)
		pending, running, failed := 0, 0, 0
		for _, it := range items {
			j, _ := it.(map[string]any)
			s, _ := j["status"].(string)
			if s == "pending" {
				pending++
			}
			if s == "running" {
				running++
			}
			if s == "failed" {
				failed++
			}
		}
		fmt.Printf("Jobs: %d pending, %d running, %d failed\n", pending, running, failed)
	} else {
		fmt.Println("Jobs: unable to fetch (" + err.Error() + ")")
	}

	if healthDeep {
		var footer any
		if err := c.GetJSON(context.Background(), "/api/v1/footer/status", &footer); err != nil {
			output.PrintBoolColored("Footer", false, err.Error())
			overall = false
		} else {
			output.PrintBoolColored("Footer", true, "")
			if stringsEqualFoldJSON(outputFmt) {
				printValue(footer)
			}
		}
		var overview any
		if err := c.GetJSON(context.Background(), "/api/v1/metrics/overview", &overview); err != nil {
			output.PrintBoolColored("Metrics", false, err.Error())
		} else {
			output.PrintBoolColored("Metrics", true, "")
			if stringsEqualFoldJSON(outputFmt) {
				printValue(overview)
			}
		}
	}

	if overall {
		fmt.Println("Overall: OK")
	} else {
		fmt.Println("Overall: DEGRADED")
	}
}

func init() {
	rootCmd.AddCommand(healthCmd)
	healthCmd.Flags().BoolVar(&healthWatch, "watch", false, "Refresh periodically")
	healthCmd.Flags().DurationVar(&healthWatchInterval, "interval", 5*time.Second, "Watch interval")
	healthCmd.Flags().BoolVar(&healthDeep, "deep", false, "Also probe footer/status + metrics/overview")
}
