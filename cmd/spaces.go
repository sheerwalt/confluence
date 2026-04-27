package cmd

import (
	"github.com/sheerwally/confluence/internal/client"
	"github.com/sheerwally/confluence/internal/output"
	"github.com/spf13/cobra"
)

// spacesCmd lists spaces visible to the configured user. It's a thin
// adapter: parse flags, call the client, map to output.Space, hand off
// to the renderer. All real work (pagination, sorting, column rendering)
// lives in tested packages.
var spacesCmd = &cobra.Command{
	Use:   "spaces",
	Short: "List Confluence spaces",
	Long: `List Confluence spaces visible to the configured user.

By default only global spaces are shown. Pass --all to include personal
spaces. Output is a tab-aligned table; pass --json for machine-readable
output. Use --columns to customize which columns appear and --sort to
change the ordering (default: key ascending).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		allFlag, _ := cmd.Flags().GetBool("all")
		sortBy, _ := cmd.Flags().GetString("sort")
		reverse, _ := cmd.Flags().GetBool("reverse")
		columns, _ := cmd.Flags().GetStringSlice("columns")

		if err := validateSpaceListFlags(sortBy, columns); err != nil {
			return err
		}

		spaces, err := confluenceClient.ListSpaces(allFlag)
		if err != nil {
			return err
		}

		outSpaces := clientSpacesToOutput(spaces)

		if err := output.SortSpaces(outSpaces, sortBy, reverse); err != nil {
			return err
		}

		if jsonOutput {
			return output.RenderJSON(outSpaces, cmd.OutOrStdout())
		}
		return output.RenderSpaceTable(outSpaces, spaceColumnsOrDefault(columns), cmd.OutOrStdout())
	},
}

// clientSpacesToOutput maps the client's wire-shaped Space to the
// output package's flat Space used for rendering. Kept local for now —
// when T21/T22/T23 need similar mappings we can hoist shared helpers
// into cmd/mapping.go.
func clientSpacesToOutput(in []client.Space) []output.Space {
	out := make([]output.Space, len(in))
	for i, s := range in {
		out[i] = output.Space{ID: s.ID, Key: s.Key, Name: s.Name, Type: s.Type}
	}
	return out
}

func init() {
	spacesCmd.Flags().Bool("all", false, "Include personal spaces")
	addSpaceListFlags(spacesCmd)
	rootCmd.AddCommand(spacesCmd)
}
