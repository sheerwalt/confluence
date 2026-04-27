package output

import (
	"fmt"
	"strings"
	"time"
)

// DefaultPageColumns is the column set used for `pages` and `search`
// when --columns is not specified. Kept short enough to fit 120-column
// terminals while still showing the fields most reviewers actually
// scan: identifier, what the page is, where it lives, how fresh it
// is, and who touched it last.
var DefaultPageColumns = []string{"id", "title", "space", "updated", "author"}

// ValidPageColumns lists every column name RenderPageColumn accepts.
// Commands import this slice so --help text and validation errors stay
// in sync with the renderer.
var ValidPageColumns = []string{
	"id", "title", "space", "updated", "created", "author", "url", "age", "labels",
}

// DefaultSpaceColumns is the column set used for `spaces` when --columns
// is not specified. Key comes first because it's what humans actually
// type into `pages --space KEY`.
var DefaultSpaceColumns = []string{"key", "name", "type", "id"}

// ValidSpaceColumns lists every column name RenderSpaceColumn accepts.
var ValidSpaceColumns = []string{"key", "name", "type", "id"}

// Space is the flat projection of a Confluence space used by the output
// package for column formatting. Commands build it from a client.Space
// before rendering. Unlike pages, spaces have a user-facing `key`
// (e.g. "DOCS") that's distinct from their numeric `id`.
type Space struct {
	ID   string
	Key  string
	Name string
	Type string // "global", "personal", etc.
}

// RenderPageColumn returns the string value of a single column for a
// page. `now` is used only by the "age" column so tests can pin time
// without touching a package-level clock. Unknown columns produce an
// error that names the offender AND the valid set, so CLI users see an
// actionable message the first time they mistype.
func RenderPageColumn(p Page, col string, now time.Time) (string, error) {
	switch col {
	case "id":
		return p.ID, nil
	case "title":
		return p.Title, nil
	case "space":
		return p.Space, nil
	case "updated":
		return formatDate(p.Updated), nil
	case "created":
		return formatDate(p.Created), nil
	case "author":
		return p.Author, nil
	case "url":
		return p.URL, nil
	case "age":
		return ageOf(p.Created, now), nil
	case "labels":
		// Comma-space for readability. Empty slice → empty string so
		// the column stays blank rather than showing a stray separator.
		return strings.Join(p.Labels, ", "), nil
	default:
		return "", fmt.Errorf("unknown column %q. Valid: %s", col, strings.Join(ValidPageColumns, ", "))
	}
}

// RenderSpaceColumn returns the string value of a single column for a
// space. Spaces have no time-based columns, so no `now` parameter.
func RenderSpaceColumn(s Space, col string) (string, error) {
	switch col {
	case "key":
		return s.Key, nil
	case "name":
		return s.Name, nil
	case "type":
		return s.Type, nil
	case "id":
		return s.ID, nil
	default:
		return "", fmt.Errorf("unknown column %q. Valid: %s", col, strings.Join(ValidSpaceColumns, ", "))
	}
}

// formatDate renders a time as YYYY-MM-DD. Zero times become "-" so
// missing-field rows don't display a misleading "0001-01-01".
func formatDate(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Format("2006-01-02")
}

// ageOf returns a human-readable age like "10d" for a page's creation
// time, relative to `now`. Zero times render "-". Matches jira's format
// so reviewers switching between tools don't have to re-learn the unit.
func ageOf(created, now time.Time) string {
	if created.IsZero() {
		return "-"
	}
	if now.Before(created) {
		return "0d"
	}
	days := int(now.Sub(created).Hours() / 24)
	return fmt.Sprintf("%dd", days)
}
