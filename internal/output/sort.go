package output

import (
	"fmt"
	"sort"
	"time"
)

// Page is the flat projection of a Confluence page used by the output
// package for sorting, column formatting, and rendering. Commands
// construct it from a client.Page (see internal/client) before handing
// the slice to SortPages / format helpers.
type Page struct {
	ID      string
	Title   string
	Space   string    // space key (e.g. "DOCS")
	Author  string    // display name or email of the last editor
	Created time.Time // page creation timestamp
	Updated time.Time // last-edit / version timestamp
	URL     string    // absolute web UI URL
	Labels  []string
}

// ValidSortFields lists the values accepted by SortPages. The default
// sort (when sortBy is empty) is "updated" descending — the freshest
// pages bubble to the top, matching Confluence's own default. "age" is
// an alias for "created" (older-first ascending, newer-first descending).
var ValidSortFields = []string{"title", "updated", "created", "age", "space", "author", "id", "url"}

// SortPages sorts pages in place by the named field. An empty field
// applies the default sort: updated descending. If reverse is true the
// order is inverted (so default + reverse == updated ascending, and
// e.g. "title" + reverse == Z→A).
//
// Time-based sorts ("updated", "created"/"age", and the default) tiebreak
// on ID ascending so --json output is deterministic across runs. The
// tiebreak does not flip with reverse — identical timestamps always
// produce the same order.
func SortPages(pages []Page, sortBy string, reverse bool) error {
	if sortBy == "" {
		// Default == updated desc. Delegating keeps the two branches from
		// diverging: outer reverse=false → inner reverse=true → desc.
		return SortPages(pages, "updated", !reverse)
	}

	switch sortBy {
	case "title":
		sort.SliceStable(pages, func(i, j int) bool {
			a, b := pages[i].Title, pages[j].Title
			if reverse {
				return a > b
			}
			return a < b
		})
	case "updated":
		sort.SliceStable(pages, func(i, j int) bool {
			a, b := pages[i].Updated, pages[j].Updated
			if a.Equal(b) {
				return pages[i].ID < pages[j].ID
			}
			if reverse {
				return a.After(b)
			}
			return a.Before(b)
		})
	case "created", "age":
		sort.SliceStable(pages, func(i, j int) bool {
			a, b := pages[i].Created, pages[j].Created
			if a.Equal(b) {
				return pages[i].ID < pages[j].ID
			}
			if reverse {
				return a.After(b)
			}
			return a.Before(b)
		})
	case "space":
		sort.SliceStable(pages, func(i, j int) bool {
			a, b := pages[i].Space, pages[j].Space
			if reverse {
				return a > b
			}
			return a < b
		})
	case "author":
		sort.SliceStable(pages, func(i, j int) bool {
			a, b := pages[i].Author, pages[j].Author
			if reverse {
				return a > b
			}
			return a < b
		})
	case "id":
		sort.SliceStable(pages, func(i, j int) bool {
			a, b := pages[i].ID, pages[j].ID
			if reverse {
				return a > b
			}
			return a < b
		})
	case "url":
		sort.SliceStable(pages, func(i, j int) bool {
			a, b := pages[i].URL, pages[j].URL
			if reverse {
				return a > b
			}
			return a < b
		})
	default:
		return fmt.Errorf("unknown sort field %q. Valid: %v", sortBy, ValidSortFields)
	}
	return nil
}

// ValidSpaceSortFields lists the values accepted by SortSpaces. Spaces
// have no time-based columns, so the set is smaller than ValidSortFields.
// The default sort (when sortBy is empty) is "key" ascending — the key is
// the handle users actually type into `pages --space KEY`, so alphabetical
// order is the most useful default for humans scanning the list.
var ValidSpaceSortFields = []string{"key", "name", "type", "id"}

// SortSpaces sorts spaces in place by the named field. An empty field
// applies the default sort: key ascending. If reverse is true the order
// is inverted (so default + reverse == key descending).
//
// Mirrors SortPages's shape so commands can treat them interchangeably.
// There are no time-based fields here, so no ID tiebreak — sort.SliceStable
// preserves input order for equal keys, which is good enough for tables.
func SortSpaces(spaces []Space, sortBy string, reverse bool) error {
	if sortBy == "" {
		// Default == key asc. Delegate so the two branches stay in sync.
		return SortSpaces(spaces, "key", reverse)
	}

	switch sortBy {
	case "key":
		sort.SliceStable(spaces, func(i, j int) bool {
			a, b := spaces[i].Key, spaces[j].Key
			if reverse {
				return a > b
			}
			return a < b
		})
	case "name":
		sort.SliceStable(spaces, func(i, j int) bool {
			a, b := spaces[i].Name, spaces[j].Name
			if reverse {
				return a > b
			}
			return a < b
		})
	case "type":
		sort.SliceStable(spaces, func(i, j int) bool {
			a, b := spaces[i].Type, spaces[j].Type
			if reverse {
				return a > b
			}
			return a < b
		})
	case "id":
		sort.SliceStable(spaces, func(i, j int) bool {
			a, b := spaces[i].ID, spaces[j].ID
			if reverse {
				return a > b
			}
			return a < b
		})
	default:
		return fmt.Errorf("unknown sort field %q. Valid: %v", sortBy, ValidSpaceSortFields)
	}
	return nil
}
