package cmd

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

var versionCmd = &cobra.Command{
	Use:   "version",
	Short: "Show version info",
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var out map[string]string
		if err := c.JSON(context.Background(), "GET", "/api/v1/version", nil, &out); err != nil {
			fmt.Fprintln(os.Stderr, "Error:", err)
			os.Exit(1)
		}
		for k, v := range out {
			fmt.Printf("%s: %s\n", k, v)
		}
	},
}

func init() {
	rootCmd.AddCommand(versionCmd)
}
