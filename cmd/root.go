package cmd

import "github.com/spf13/cobra"

var rootCmd = &cobra.Command{
	Use:   "cachelens",
	Short: "Debug HTTP caching for any URL",
	Long: `cachelens inspects HTTP response headers to diagnose why a URL is or isn't
being cached. It auto-detects the CDN, reads universal and CDN-specific cache
headers, and explains the result in plain English.`,
}

// Execute is called by main.go to start the CLI.
func Execute() error {
	return rootCmd.Execute()
}
