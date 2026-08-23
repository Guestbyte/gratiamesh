package cmd

import (
    "fmt"

    "github.com/spf13/cobra"
)

var (
    logsType   string
    logsStatus string
    logsLimit  int
)

var logsCmd = &cobra.Command{
    Use:   "logs",
    Short: "Show activity logs (jobs for MVP)",
    Run: func(cmd *cobra.Command, args []string) {
        if logsType == "" || logsType == "jobs" {
            fmt.Println("Type: jobs")
            getLimit = logsLimit
            getStatus = logsStatus
            getJobs("")
            return
        }
        fmt.Println("Only --type jobs is supported in MVP.")
    },
}

func init() {
    rootCmd.AddCommand(logsCmd)
    logsCmd.Flags().StringVarP(&logsType, "type", "t", "jobs", "Log type: jobs")
    logsCmd.Flags().StringVarP(&logsStatus, "status", "s", "", "Filter by status")
    logsCmd.Flags().IntVarP(&logsLimit, "limit", "l", 50, "Max items")
}
