package cmd

import (
    "context"
    "fmt"

    "github.com/spf13/cobra"

    "github.com/gratiamesh/cli/internal/output"
)

var healthCmd = &cobra.Command{
    Use:   "health",
    Short: "Check server health",
    Run: func(cmd *cobra.Command, args []string) {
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

        if overall {
            fmt.Println("Overall: OK")
        } else {
            fmt.Println("Overall: DEGRADED")
        }
    },
}

func init() {
    rootCmd.AddCommand(healthCmd)
}
