package cmd

import (
	"fmt"
	"os"

	"github.com/sheerwally/confluence/internal/client"
	"github.com/sheerwally/confluence/internal/config"
	"github.com/spf13/cobra"
)

var (
	jsonOutput       bool
	confluenceClient *client.Client
	// confluenceConfig is populated alongside confluenceClient in
	// PersistentPreRunE. Commands that need to read settings beyond
	// what the client exposes (e.g., ObsidianWikilinks, which feeds
	// storage.Options) read this directly.
	confluenceConfig *config.Config
)

var rootCmd = &cobra.Command{
	Use:   "confluence",
	Short: "Confluence CLI for architectural content review",
	Long: `A read-only command-line tool for querying Confluence Cloud.

Built to support architectural content review, this tool provides fast
access to spaces, pages, and page content from the terminal. All API
calls are GET requests — it cannot create, modify, or delete anything
in Confluence.

Configure credentials via environment variables (CONFLUENCE_BASE_URL,
CONFLUENCE_EMAIL, CONFLUENCE_API_TOKEN) or a config file
(~/.confluence/config.yaml).`,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		// Skip config loading for commands that don't need Confluence access
		switch cmd.Name() {
		case "man", "help", "completion", "bash", "zsh", "fish", "powershell":
			return nil
		}
		cfg, err := config.Load()
		if err != nil {
			return err
		}
		confluenceConfig = cfg
		confluenceClient = client.New(cfg)
		return nil
	},
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&jsonOutput, "json", false, "Output as JSON")
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
