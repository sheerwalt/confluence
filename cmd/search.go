package cmd

import (
	"time"

	"github.com/sheerwally/confluence/internal/output"
	"github.com/spf13/cobra"
)

// searchCmd runs a CQL (Confluence Query Language) search. It's a thin
// wrapper around client.Search: the CQL string is passed through to the
// v1 /rest/api/content/search endpoint verbatim (our client URL-encodes
// it), and results are mapped into the same output.Page shape used by
// the pages command so --sort, --reverse, --columns, and --json all
// behave identically.
//
// The default --limit of 25 matches the v1 API page size; users can
// pass --limit 0 to fetch every matching result.
var searchCmd = &cobra.Command{
	Use:   "search <CQL>",
	Short: "Search Confluence pages with CQL",
	Long: `Run a CQL (Confluence Query Language) search.

Examples:
  confluence search 'space = "DEV" AND label = adr'
  confluence search 'type = page AND created > "2026-01-01"'

See https://developer.atlassian.com/server/confluence/advanced-searching-using-cql/
for CQL syntax.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		cql := args[0]
		limit, _ := cmd.Flags().GetInt("limit")
		sortBy, _ := cmd.Flags().GetString("sort")
		reverse, _ := cmd.Flags().GetBool("reverse")
		columns, _ := cmd.Flags().GetStringSlice("columns")

		if err := validatePageListFlags(sortBy, columns); err != nil {
			return err
		}

		pages, err := confluenceClient.Search(cql, limit)
		if err != nil {
			return err
		}

		outPages := clientPagesToOutput(pages)

		if err := output.SortPages(outPages, sortBy, reverse); err != nil {
			return err
		}

		if jsonOutput {
			return output.RenderJSON(outPages, cmd.OutOrStdout())
		}
		return output.RenderPageTable(outPages, pageColumnsOrDefault(columns), time.Now(), cmd.OutOrStdout())
	},
}

func init() {
	searchCmd.Flags().Int("limit", 25, "Maximum results (0 = unlimited)")
	addPageListFlags(searchCmd)
	rootCmd.AddCommand(searchCmd)
}
