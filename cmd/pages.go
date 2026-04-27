package cmd

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/sheerwally/confluence/internal/client"
	"github.com/sheerwally/confluence/internal/output"
	"github.com/spf13/cobra"
)

// pagesCmd lists pages matching a combination of filters. Most filters map
// directly onto client.PageListOpts which handles the split between
// API-level params (space, parent) and post-fetch local filters (label,
// title substring, updated-since). This command is a thin translation layer:
// parse flags → build opts → call client → map to output.Page → render.
var pagesCmd = &cobra.Command{
	Use:   "pages",
	Short: "List Confluence pages with filters",
	Long: `List Confluence pages matching the supplied filters.

Filters combine with AND semantics. --space and --label may be repeated to
include multiple values; --label requires a page to carry ALL named labels.
--updated-since accepts either an absolute date (YYYY-MM-DD) or a duration
ago (Nd, Nh, Nw).

Output is a tab-aligned table; pass --json for machine-readable output. Use
--columns to customize which columns appear and --sort to change the
ordering (default: updated descending).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		spaceKeys, _ := cmd.Flags().GetStringSlice("space")
		labels, _ := cmd.Flags().GetStringSlice("label")
		parent, _ := cmd.Flags().GetString("parent")
		updatedSinceRaw, _ := cmd.Flags().GetString("updated-since")
		authorEmail, _ := cmd.Flags().GetString("author")
		titleContains, _ := cmd.Flags().GetString("title-contains")
		limit, _ := cmd.Flags().GetInt("limit")

		sortBy, _ := cmd.Flags().GetString("sort")
		reverse, _ := cmd.Flags().GetBool("reverse")
		columns, _ := cmd.Flags().GetStringSlice("columns")

		if err := validatePageListFlags(sortBy, columns); err != nil {
			return err
		}

		updatedSince, err := parseSinceFlag(updatedSinceRaw)
		if err != nil {
			return err
		}

		opts := client.PageListOpts{
			SpaceKeys:     spaceKeys,
			Labels:        labels,
			ParentID:      parent,
			UpdatedSince:  updatedSince,
			AuthorEmail:   authorEmail,
			TitleContains: titleContains,
			Limit:         limit,
		}

		pages, err := confluenceClient.ListPages(opts)
		if err != nil {
			return err
		}

		outPages := clientPagesToOutput(pages)

		// Limit was already applied inside client.ListPages (after local
		// filters), so we only need to sort here. Sorting after the limit
		// is fine because all returned items passed every filter.
		if err := output.SortPages(outPages, sortBy, reverse); err != nil {
			return err
		}

		if jsonOutput {
			return output.RenderJSON(outPages, cmd.OutOrStdout())
		}
		return output.RenderPageTable(outPages, pageColumnsOrDefault(columns), time.Now(), cmd.OutOrStdout())
	},
}

// clientPagesToOutput maps the client's wire-shaped Page to the flat
// output.Page used for rendering.
//
// Field choices worth calling out:
//
//   - Author: v2 exposes both top-level AuthorID (original creator) and
//     Version.AuthorID (last editor). For a "who touched this last" column
//     the version author is more useful, so that's what we use. Falls back
//     to the top-level AuthorID when Version.AuthorID is empty.
//
//   - Updated: v2's Version.CreatedAt is the timestamp of the latest
//     version, i.e. the last-modified time. Falls back to top-level
//     CreatedAt if Version.CreatedAt is zero (shouldn't happen for normal
//     pages but defensive).
//
//   - URL: p.Links.WebUI from v2 is a relative path like
//     "/spaces/DEV/pages/123/Title". We pass it through verbatim for now
//     (matches raw API response and keeps the table narrow). A future
//     task can prefix with the configured base URL if absolute URLs are
//     preferred.
func clientPagesToOutput(in []client.Page) []output.Page {
	out := make([]output.Page, len(in))
	for i, p := range in {
		author := p.Version.AuthorID
		if author == "" {
			author = p.AuthorID
		}
		updated := p.Version.CreatedAt
		if updated.IsZero() {
			updated = p.CreatedAt
		}
		out[i] = output.Page{
			ID:      p.ID,
			Title:   p.Title,
			Space:   p.SpaceKey,
			Author:  author,
			Created: p.CreatedAt,
			Updated: updated,
			URL:     p.Links.WebUI,
			Labels:  p.Labels,
		}
	}
	return out
}

// parseSinceFlag parses the --updated-since flag value.
//
// Accepted forms:
//   - empty string       → zero time.Time, nil error (means "no filter")
//   - "2006-01-02"       → absolute date
//   - "Nd", "Nh", "Nw"   → duration ago (days, hours, weeks)
//
// Months/years are deliberately unsupported because their length is
// ambiguous (30 days vs 31 vs 28) — callers who want that can pass an
// absolute date.
func parseSinceFlag(s string) (time.Time, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return time.Time{}, nil
	}
	// Absolute date first — its format is unambiguous and doesn't collide
	// with the duration shorthand.
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	// Duration-ago: last byte is the unit, everything before is the count.
	if len(s) >= 2 {
		unit := s[len(s)-1]
		nStr := s[:len(s)-1]
		if n, err := strconv.Atoi(nStr); err == nil {
			var d time.Duration
			switch unit {
			case 'd':
				d = time.Duration(n) * 24 * time.Hour
			case 'h':
				d = time.Duration(n) * time.Hour
			case 'w':
				d = time.Duration(n) * 7 * 24 * time.Hour
			default:
				return time.Time{}, fmt.Errorf("unknown duration unit %q (expected d, h, w)", string(unit))
			}
			return time.Now().Add(-d), nil
		}
	}
	return time.Time{}, fmt.Errorf("invalid --updated-since value %q (expected YYYY-MM-DD or Nd/Nh/Nw)", s)
}

func init() {
	pagesCmd.Flags().StringSlice("space", nil, "Filter by space key (repeatable)")
	pagesCmd.Flags().StringSlice("label", nil, "Filter by label (repeatable; page must carry ALL labels)")
	pagesCmd.Flags().String("parent", "", "Filter to children of this page ID")
	pagesCmd.Flags().String("updated-since", "", "Only pages updated since this date (YYYY-MM-DD) or duration ago (e.g. 30d, 6h, 2w)")
	pagesCmd.Flags().String("author", "", "Filter by author email (currently a no-op; reserved)")
	pagesCmd.Flags().String("title-contains", "", "Case-insensitive substring match on title")
	pagesCmd.Flags().Int("limit", 50, "Maximum number of pages to return (0 = unlimited)")
	addPageListFlags(pagesCmd)
	rootCmd.AddCommand(pagesCmd)
}
