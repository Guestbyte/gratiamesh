package cmd

import (
	"context"
	"fmt"
	"net/http"

	"github.com/spf13/cobra"
)

var (
	poolSimFailed []string
	poolSimCaps   []string
	poolPinMember string
	poolPinEffort string
	poolPinClear  bool
)

var llmPoolCmd = &cobra.Command{
	Use:   "pool",
	Short: "Inspect, simulate, and pin virtual Model Pools",
}

var llmPoolHealthCmd = &cobra.Command{
	Use:   "health <pool-id>",
	Short: "Show live per-member health for a Model Pool",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		var out any
		if err := c.GetJSON(context.Background(), "/api/v1/llm/"+args[0]+"/pool/health", &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var llmPoolSimulateCmd = &cobra.Command{
	Use:   "simulate <pool-id>",
	Short: "Dry-run pool routing and failover without spending tokens",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		c := newClient()
		body := map[string]any{
			"failed_llm_ids":       poolSimFailed,
			"require_capabilities": poolSimCaps,
		}
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/llm/"+args[0]+"/pool/simulate", body, &out); err != nil {
			die(err)
		}
		printValue(out)
	},
}

var llmPoolPinCmd = &cobra.Command{
	Use:   "pin <pool-id>",
	Short: "Pin a Model Pool to a specific member (or --clear to return to automatic)",
	Args:  cobra.ExactArgs(1),
	Run: func(cmd *cobra.Command, args []string) {
		if !poolPinClear && poolPinMember == "" {
			dief("specify --member <llm-id> or --clear")
		}
		body := map[string]any{
			"pinned_llm_id":           poolPinMember,
			"pinned_reasoning_effort": poolPinEffort,
		}
		if poolPinClear {
			body["pinned_llm_id"] = ""
			body["pinned_reasoning_effort"] = ""
		}
		c := newClient()
		var out any
		if err := c.JSON(context.Background(), http.MethodPost, "/api/v1/llm/"+args[0]+"/pool/pin", body, &out); err != nil {
			die(err)
		}
		if poolPinClear {
			fmt.Println("Pool pin cleared")
		} else {
			fmt.Println("Pool pinned to", poolPinMember)
		}
		printValue(out)
	},
}

func init() {
	llmCmd.AddCommand(llmPoolCmd)
	llmPoolCmd.AddCommand(llmPoolHealthCmd)
	llmPoolCmd.AddCommand(llmPoolSimulateCmd)
	llmPoolCmd.AddCommand(llmPoolPinCmd)

	llmPoolSimulateCmd.Flags().StringSliceVar(&poolSimFailed, "fail", nil, "Simulate failure of member LLM ID(s)")
	llmPoolSimulateCmd.Flags().StringSliceVar(&poolSimCaps, "cap", nil, "Require capability (tools|vision|reasoning)")
	llmPoolPinCmd.Flags().StringVar(&poolPinMember, "member", "", "Member LLM UUID to pin")
	llmPoolPinCmd.Flags().StringVar(&poolPinEffort, "effort", "", "Optional reasoning_effort disambiguator")
	llmPoolPinCmd.Flags().BoolVar(&poolPinClear, "clear", false, "Clear admin pin and return to automatic routing")
}
