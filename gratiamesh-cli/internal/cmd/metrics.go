package cmd

import (
	"context"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"
)

var metricsKind string

var metricsCmd = &cobra.Command{
	Use:   "metrics [overview|chat|footer|prometheus]",
	Short: "Show platform metrics",
	Args:  cobra.MaximumNArgs(1),
	ValidArgs: []string{"overview", "chat", "footer", "prometheus"},
	Run: func(cmd *cobra.Command, args []string) {
		kind := metricsKind
		if len(args) > 0 {
			kind = args[0]
		}
		if kind == "" {
			kind = "overview"
		}
		c := newClient()
		switch kind {
		case "overview":
			var out any
			if err := c.GetJSON(context.Background(), "/api/v1/metrics/overview", &out); err != nil {
				die(err)
			}
			printValue(out)
		case "chat":
			var out any
			if err := c.GetJSON(context.Background(), "/api/v1/metrics/chat", &out); err != nil {
				die(err)
			}
			printValue(out)
		case "footer":
			var out any
			if err := c.GetJSON(context.Background(), "/api/v1/footer/status", &out); err != nil {
				die(err)
			}
			printValue(out)
		case "prometheus", "prom":
			resp, err := c.Do(context.Background(), http.MethodGet, "/metrics", nil)
			if err != nil {
				die(err)
			}
			defer resp.Body.Close()
			if resp.StatusCode >= 400 {
				dief("HTTP %d fetching /metrics", resp.StatusCode)
			}
			raw, _ := io.ReadAll(resp.Body)
			fmt.Print(string(raw))
		default:
			dief("unknown metrics kind %q (overview|chat|footer|prometheus)", kind)
		}
	},
}

func init() {
	rootCmd.AddCommand(metricsCmd)
	metricsCmd.Flags().StringVar(&metricsKind, "type", "overview", "overview|chat|footer|prometheus")
}
