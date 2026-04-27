package output

import (
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"time"
)

// RenderPageTable writes a tab-aligned table of `pages` to `w` using the
// column names in `columns`. A header row is always emitted (even for an
// empty page list) so callers can pipe to `column -t`, awk, etc. and
// still see the schema. `now` flows through to the "age" column so
// tests can pin time without touching a package-level clock.
//
// Each cell is produced by RenderPageColumn; an error from any cell
// aborts the whole render and is returned verbatim. The writer may
// receive a partial row when that happens — commands should check err
// before printing anything else.
func RenderPageTable(pages []Page, columns []string, now time.Time, w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	// Header: column names upper-cased. Matches the convention used in
	// jira's columns helper and Kubernetes-style CLIs so reviewers can
	// visually separate the header from data rows at a glance.
	headers := make([]string, len(columns))
	for i, c := range columns {
		headers[i] = strings.ToUpper(c)
	}
	if _, err := fmt.Fprintln(tw, strings.Join(headers, "\t")); err != nil {
		return err
	}

	for _, p := range pages {
		cells := make([]string, len(columns))
		for i, c := range columns {
			v, err := RenderPageColumn(p, c, now)
			if err != nil {
				return err
			}
			cells[i] = v
		}
		if _, err := fmt.Fprintln(tw, strings.Join(cells, "\t")); err != nil {
			return err
		}
	}

	return tw.Flush()
}

// RenderSpaceTable writes a tab-aligned table of `spaces` with a header
// row. Spaces have no time-based columns so there's no `now` parameter.
// See RenderPageTable for error-handling semantics.
func RenderSpaceTable(spaces []Space, columns []string, w io.Writer) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)

	headers := make([]string, len(columns))
	for i, c := range columns {
		headers[i] = strings.ToUpper(c)
	}
	if _, err := fmt.Fprintln(tw, strings.Join(headers, "\t")); err != nil {
		return err
	}

	for _, s := range spaces {
		cells := make([]string, len(columns))
		for i, c := range columns {
			v, err := RenderSpaceColumn(s, c)
			if err != nil {
				return err
			}
			cells[i] = v
		}
		if _, err := fmt.Fprintln(tw, strings.Join(cells, "\t")); err != nil {
			return err
		}
	}

	return tw.Flush()
}

// RenderJSON marshals `v` as pretty-printed JSON (2-space indent) and
// writes it to `w` with a single trailing newline. Used by every command
// when --json is passed. Keeping this in one place means every command's
// JSON output is byte-identical in shape, which matters for downstream
// tooling (jq, scripts) that grep for indentation.
func RenderJSON(v any, w io.Writer) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if _, err := w.Write(b); err != nil {
		return err
	}
	_, err = w.Write([]byte("\n"))
	return err
}

// RenderLabeledLines writes key/value pairs as "Key: Value" lines with
// the key right-padded to align every value in the same column. Used by
// the `get` command's header and anywhere else a single item is printed
// with labeled fields. Empty input writes nothing (no stray blank line).
//
// Pairs are written in the order given — the caller controls field
// ordering, this function just handles alignment.
func RenderLabeledLines(pairs [][2]string, w io.Writer) error {
	if len(pairs) == 0 {
		return nil
	}

	// Find the longest key so every value starts at the same column.
	maxKey := 0
	for _, p := range pairs {
		if n := len(p[0]); n > maxKey {
			maxKey = n
		}
	}

	for _, p := range pairs {
		// "%-*s" right-pads the key to maxKey characters, then a colon
		// and a single space before the value. A dedicated tabwriter
		// would also work but would add a dependency for a format this
		// simple.
		if _, err := fmt.Fprintf(w, "%-*s  %s\n", maxKey+1, p[0]+":", p[1]); err != nil {
			return err
		}
	}
	return nil
}
