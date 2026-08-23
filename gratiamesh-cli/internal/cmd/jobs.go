package cmd

import (
	"context"
	"fmt"
	"net/http"
	"strconv"

	"github.com/spf13/cobra"
)

var jobsCmd = &cobra.Command{
	Use:   "jobs",
	Short: "Background jobs ops (list failed, retry, cancel)",
}

var jobsFailedCmd = &cobra.Command{
	Use:   "failed",
	Short: "List failed background jobs",
	Run: func(cmd *cobra.Command, args []string) {
		getStatus = "failed"
		getJobs("")
	},
}

var jobsRetryCmd = &cobra.Command{
	Use:   "retry ID",
	Short: "Re-queue a background job",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var out any
		path := "/api/v1/admin/background-jobs/" + args[0] + "/retry"
		if err := c.JSON(context.Background(), http.MethodPost, path, nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Retried job", shortID(args[0]))
		if out != nil {
			printValue(out)
		}
	},
}

var jobsCancelCmd = &cobra.Command{
	Use:   "cancel ID",
	Short: "Cancel a pending/running background job",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var out any
		path := "/api/v1/admin/background-jobs/" + args[0] + "/cancel"
		if err := c.JSON(context.Background(), http.MethodPost, path, nil, &out); err != nil {
			die(err)
		}
		fmt.Println("Cancelled job", shortID(args[0]))
		if out != nil {
			printValue(out)
		}
	},
}

var jobsBulkRetryCmd = &cobra.Command{
	Use:   "bulk-retry",
	Short: "Bulk retry jobs by numeric IDs (--ids 1,2,3)",
	Run: func(cmd *cobra.Command, args []string) {
		rawIDs, _ := cmd.Flags().GetStringSlice("ids")
		if len(rawIDs) == 0 {
			dief("--ids required (numeric job IDs)")
		}
		ids := make([]int64, 0, len(rawIDs))
		for _, s := range rawIDs {
			n, err := strconv.ParseInt(s, 10, 64)
			if err != nil || n <= 0 {
				dief("invalid job id %q (expected positive integer)", s)
			}
			ids = append(ids, n)
		}
		c := newClient()
		var out any
		body := map[string]any{"ids": ids}
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/admin/background-jobs/bulk/retry", body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

func init() {
	rootCmd.AddCommand(jobsCmd)
	jobsCmd.AddCommand(jobsFailedCmd)
	jobsCmd.AddCommand(jobsRetryCmd)
	jobsCmd.AddCommand(jobsCancelCmd)
	jobsCmd.AddCommand(jobsBulkRetryCmd)
	jobsBulkRetryCmd.Flags().StringSlice("ids", nil, "Numeric job IDs to retry")
}
