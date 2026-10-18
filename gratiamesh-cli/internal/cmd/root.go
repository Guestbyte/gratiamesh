package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/gratiamesh/cli/internal/client"
	"github.com/gratiamesh/cli/internal/config"
)

var (
	cfgFile  string
	profile  string
	server   string
	apiKey   string
	insecure bool
	outputFmt string

	mgr *config.Manager
)

var rootCmd = &cobra.Command{
	Use:   "gratiamesh",
	Short: "GratiaMesh CLI - kubectl-style client",
	Long:  `A CLI for managing GratiaMesh via REST API.`,
}

func Execute() error {
	return rootCmd.Execute()
}

func init() {
	cobra.OnInitialize(initConfig)

	rootCmd.PersistentFlags().StringVar(&cfgFile, "config", "", "config file (default is $HOME/.config/gratiamesh/config.yaml)")
	rootCmd.PersistentFlags().StringVarP(&server, "server", "s", "http://localhost:8080", "GratiaMesh server URL")
	rootCmd.PersistentFlags().StringVar(&apiKey, "api-key", "", "API key (sl_*) for authentication")
	rootCmd.PersistentFlags().StringVar(&profile, "profile", "default", "Profile name")
	rootCmd.PersistentFlags().BoolVar(&insecure, "insecure", false, "Skip TLS certificate verification")
	rootCmd.PersistentFlags().StringVarP(&outputFmt, "output", "o", "table", "Output format: table, json, yaml")
}

func initConfig() {
	mgr = config.NewManager()
	if cfgFile != "" {
		viper.SetConfigFile(cfgFile)
		_ = viper.ReadInConfig()
	}
	p := mgr.GetProfile(profile)
	if server == "" {
		server = p.ServerURL
	}
	if apiKey == "" {
		apiKey = p.APIKey
	}
	if !insecure {
		insecure = p.Insecure
	}
	if server == "" {
		server = "http://localhost:8080"
	}
}

func newClient() *client.Client {
	// Prefer API key over token
	tok := apiKey
	if tok == "" {
		p := mgr.GetProfile(profile)
		tok = p.APIKey
		if tok == "" {
			tok = p.Token
		}
	}
	return client.NewClient(server, tok, insecure)
}

var _ = fmt.Sprintf
var _ = os.Exit
