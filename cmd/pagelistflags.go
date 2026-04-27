package cmd

import (
	"fmt"
	"strings"

	"github.com/sheerwally/confluence/internal/output"
	"github.com/spf13/cobra"
)

// addPageListFlags registers --sort, --reverse, and --columns on commands
// that produce a list of pages (pages, search, get list output). Valid
// values come from the output package so --help text stays in sync with
// the renderer.
func addPageListFlags(cmd *cobra.Command) {
	cmd.Flags().String("sort", "",
		fmt.Sprintf("Sort by field. Valid: %s", strings.Join(output.ValidSortFields, ", ")))
	cmd.Flags().Bool("reverse", false, "Reverse the sort order")
	cmd.Flags().StringSlice("columns", nil,
		fmt.Sprintf("Columns to display (comma-separated). Valid: %s. Default: %s",
			strings.Join(output.ValidPageColumns, ", "),
			strings.Join(output.DefaultPageColumns, ",")))
}

// addSpaceListFlags registers --sort, --reverse, and --columns on the
// `spaces` command. Same flag names as addPageListFlags, but --columns
// advertises the space-specific valid/default sets.
//
// Note: spaces don't have time-based fields, so output.ValidSortFields
// is still reused — SortPages/validatePageListFlags only fires for page
// lists. Space sorting is handled separately by the spaces command.
func addSpaceListFlags(cmd *cobra.Command) {
	cmd.Flags().String("sort", "",
		"Sort by field (key, name, type, id)")
	cmd.Flags().Bool("reverse", false, "Reverse the sort order")
	cmd.Flags().StringSlice("columns", nil,
		fmt.Sprintf("Columns to display (comma-separated). Valid: %s. Default: %s",
			strings.Join(output.ValidSpaceColumns, ", "),
			strings.Join(output.DefaultSpaceColumns, ",")))
}

// validatePageListFlags checks that sort (if set) is in ValidSortFields
// and that every column (if any) is in ValidPageColumns. Returns a
// descriptive error on the first offender so RunE can surface it before
// any API calls. An empty sort or empty columns slice passes — the
// defaults are applied downstream.
func validatePageListFlags(sortBy string, columns []string) error {
	if sortBy != "" && !contains(output.ValidSortFields, sortBy) {
		return fmt.Errorf("unknown sort field %q. Valid: %s", sortBy, strings.Join(output.ValidSortFields, ", "))
	}
	for _, col := range columns {
		if !contains(output.ValidPageColumns, col) {
			return fmt.Errorf("unknown column %q. Valid: %s", col, strings.Join(output.ValidPageColumns, ", "))
		}
	}
	return nil
}

// validateSpaceListFlags is the space-column counterpart of
// validatePageListFlags. Sort validation uses output.ValidSpaceSortFields
// because spaces have no time-based fields.
func validateSpaceListFlags(sortBy string, columns []string) error {
	if sortBy != "" && !contains(output.ValidSpaceSortFields, sortBy) {
		return fmt.Errorf("unknown sort field %q. Valid: %s", sortBy, strings.Join(output.ValidSpaceSortFields, ", "))
	}
	for _, col := range columns {
		if !contains(output.ValidSpaceColumns, col) {
			return fmt.Errorf("unknown column %q. Valid: %s", col, strings.Join(output.ValidSpaceColumns, ", "))
		}
	}
	return nil
}

// pageColumnsOrDefault returns the user-supplied columns, or
// DefaultPageColumns when the slice is empty. Centralizing the default
// here keeps every page-list command consistent.
func pageColumnsOrDefault(columns []string) []string {
	if len(columns) == 0 {
		return output.DefaultPageColumns
	}
	return columns
}

// spaceColumnsOrDefault returns the user-supplied columns, or
// DefaultSpaceColumns when the slice is empty.
func spaceColumnsOrDefault(columns []string) []string {
	if len(columns) == 0 {
		return output.DefaultSpaceColumns
	}
	return columns
}

// contains reports whether s is in slice. Linear scan is fine — these
// slices are tiny (fewer than a dozen entries) and called at most once
// per flag per invocation.
func contains(slice []string, s string) bool {
	for _, v := range slice {
		if v == s {
			return true
		}
	}
	return false
}
