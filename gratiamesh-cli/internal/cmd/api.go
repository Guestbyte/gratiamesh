package cmd

import (
    "context"
    "fmt"
    "io"
    "os"
    "strings"

    "github.com/spf13/cobra"
)

var apiBody string

var apiCmd = &cobra.Command{
    Use:   "api METHOD PATH",
    Short: "Raw API call (GET, POST, PUT, DELETE, PATCH)",
    Args:  cobra.ExactArgs(2),
    Example: "gratiamesh api GET /api/v1/agents",
    Run: func(cmd *cobra.Command, args []string) {
        method := strings.ToUpper(args[0])
        path := args[1]
        var body io.Reader
        if apiBody != "" {
            body = strings.NewReader(apiBody)
        }
        c := newClient()
        resp, err := c.Do(context.Background(), method, path, body)
        if err != nil {
            fmt.Fprintln(os.Stderr, "Error:", err)
            os.Exit(1)
        }
        defer resp.Body.Close()
        b, _ := io.ReadAll(resp.Body)
        fmt.Print("HTTP ")
        fmt.Println(resp.StatusCode)
        fmt.Println(string(b))
        if resp.StatusCode >= 400 {
            os.Exit(1)
        }
    },
}

func init() {
    rootCmd.AddCommand(apiCmd)
    apiCmd.Flags().StringVarP(&apiBody, "data", "d", "", "Request body (JSON)")
}
