package cmd

import (
    "context"
    "encoding/json"
    "fmt"
    "os"

    "github.com/spf13/cobra"
)

var authCmd = &cobra.Command{
    Use:   "auth",
    Short: "Authentication commands",
}

var authLoginCmd = &cobra.Command{
    Use:   "login",
    Short: "Login with email/password",
    Run: func(cmd *cobra.Command, args []string) {
        email, _ := cmd.Flags().GetString("email")
        password, _ := cmd.Flags().GetString("password")
        if email == "" || password == "" {
            fmt.Fprintln(os.Stderr, "--email and --password required")
            os.Exit(1)
        }
        c := newClient()
        tok, err := c.Login(context.Background(), email, password)
        if err != nil {
            fmt.Fprintln(os.Stderr, "Login failed:", err)
            os.Exit(1)
        }
        p := mgr.GetProfile(profile)
        p.ServerURL = server
        p.Token = tok
        _ = mgr.SetProfile(profile, p)
        fmt.Println("Login successful. Profile saved.")
    },
}

var authWhoamiCmd = &cobra.Command{
    Use:   "whoami",
    Short: "Show current user",
    Run: func(cmd *cobra.Command, args []string) {
        c := newClient()
        var out map[string]any
        if err := c.JSON(context.Background(), "GET", "/api/v1/auth/me", nil, &out); err != nil {
            fmt.Fprintln(os.Stderr, "Error:", err)
            os.Exit(1)
        }
        b, _ := json.MarshalIndent(out, "", "  ")
        fmt.Println(string(b))
    },
}

var authLogoutCmd = &cobra.Command{
    Use:   "logout",
    Short: "Clear local credentials",
    Run: func(cmd *cobra.Command, args []string) {
        p := mgr.GetProfile(profile)
        p.Token = ""
        p.APIKey = ""
        _ = mgr.SetProfile(profile, p)
        fmt.Println("Logged out. Credentials cleared from profile.")
    },
}

var authApiKeyCmd = &cobra.Command{
    Use:   "regenerate-api-key",
    Short: "Regenerate your API key (replaces any existing)",
    Run: func(cmd *cobra.Command, args []string) {
        c := newClient()
        var out map[string]string
        if err := c.JSON(context.Background(), "POST", "/api/v1/auth/api-key/regenerate", nil, &out); err != nil {
            fmt.Fprintln(os.Stderr, "Error:", err)
            os.Exit(1)
        }
        key := out["api_key"]
        if key == "" {
            fmt.Println("No new key returned.")
            return
        }
        fmt.Println("New API key:")
        fmt.Println(key)
        fmt.Println("Save it now - it will not be shown again.")
        p := mgr.GetProfile(profile)
        p.APIKey = key
        _ = mgr.SetProfile(profile, p)
    },
}

func init() {
    rootCmd.AddCommand(authCmd)
    authCmd.AddCommand(authLoginCmd)
    authCmd.AddCommand(authWhoamiCmd)
    authCmd.AddCommand(authLogoutCmd)
    authCmd.AddCommand(authApiKeyCmd)
    authLoginCmd.Flags().String("email", "", "Email address")
    authLoginCmd.Flags().String("password", "", "Password")
}
