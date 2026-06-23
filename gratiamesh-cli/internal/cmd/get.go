package cmd

import (
    "context"
    "encoding/json"
    "fmt"
    "net/http"
    "os"
    "time"

    "github.com/spf13/cobra"

    "github.com/gratiamesh/cli/internal/output"
)

var (
    getLimit  int
    getOffset int
    getStatus string
    getKind   string
    getWide   bool
)

var getCmd = &cobra.Command{
    Use:   "get [resource]",
    Short: "Get resources (jobs, agents, etc.)",
    Args:  cobra.ExactArgs(1),
    Run: func(cmd *cobra.Command, args []string) {
        resource := args[0]
        if resource == "jobs" {
            getJobs()
        } else {
            fmt.Fprintf(os.Stderr, "Unknown resource: %s\n", resource)
            os.Exit(1)
        }
    },
}

func getJobs() {
    c := newClient()
    var result map[string]any
    path := "/api/v1/admin/background-jobs?limit=" + fmt.Sprintf("%d", getLimit)
    path = path + "&offset=" + fmt.Sprintf("%d", getOffset)
    if getStatus != "" {
        path = path + "&status=" + getStatus
    }
    if getKind != "" {
        path = path + "&kind=" + getKind
    }
    if err := c.JSON(context.Background(), http.MethodGet, path, nil, &result); err != nil {
        fmt.Fprintln(os.Stderr, "Error:", err)
        os.Exit(1)
    }
    items, ok := result["jobs"].([]any)
    if !ok {
        fmt.Println("No jobs field in response")
        return
    }

    headers := []string{"ID", "Kind", "Status", "Attempts", "Priority", "Error", "Created"}
    if getWide {
        headers = append(headers, "Updated", "Args")
    }
    var rows [][]string

    for _, it := range items {
        j, ok := it.(map[string]any)
        if !ok {
            continue
        }
        id, _ := j["id"].(string)
        kind, _ := j["kind"].(string)
        status, _ := j["status"].(string)
        attempts, _ := j["attempts"].(float64)
        priority, _ := j["priority"].(float64)
        errMsg, _ := j["error"].(string)
        if len(errMsg) > 40 {
            errMsg = errMsg[:37] + "..."
        }
        createdRaw, _ := j["created_at"].(string)
        created, parseErr1 := time.Parse(time.RFC3339, createdRaw)
        createdStr := createdRaw
        if parseErr1 == nil {
            createdStr = created.Format("2006-01-02 15:04")
        }

        row := []string{id[:8], kind, status, fmt.Sprintf("%d", int(attempts)), fmt.Sprintf("%d", int(priority)), errMsg, createdStr}
        if getWide {
            updatedRaw, _ := j["updated_at"].(string)
            updated, parseErr2 := time.Parse(time.RFC3339, updatedRaw)
            updatedStr := updatedRaw
            if parseErr2 == nil {
                updatedStr = updated.Format("2006-01-02 15:04")
            }
            argsRaw, _ := json.Marshal(j["args"])
            argsStr := string(argsRaw)
            if len(argsStr) > 40 {
                argsStr = argsStr[:37] + "..."
            }
            row = append(row, updatedStr, argsStr)
        }
        rows = append(rows, row)
    }

    output.PrintTable(headers, rows)
}

func init() {
    rootCmd.AddCommand(getCmd)
    getCmd.Flags().IntVarP(&getLimit, "limit", "", 50, "Maximum number of items to return")
    getCmd.Flags().IntVarP(&getOffset, "offset", "", 0, "Offset for pagination")
    getCmd.Flags().StringVarP(&getStatus, "status", "", "", "Filter by status")
    getCmd.Flags().StringVarP(&getKind, "kind", "", "", "Filter by job kind")
    getCmd.Flags().BoolVarP(&getWide, "wide", "w", false, "Show extra columns")
}
