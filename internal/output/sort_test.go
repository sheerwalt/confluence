package output

import (
	"strings"
	"testing"
	"time"
)

func mustTime(t *testing.T, s string) time.Time {
	t.Helper()
	ts, err := time.Parse(time.RFC3339, s)
	if err != nil {
		t.Fatalf("bad test time %q: %v", s, err)
	}
	return ts
}

func TestSortPagesByTitle(t *testing.T) {
	pages := []Page{
		{ID: "2", Title: "Bravo"},
		{ID: "1", Title: "Alpha"},
		{ID: "3", Title: "Charlie"},
	}
	if err := SortPages(pages, "title", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"1", "2", "3"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesByUpdated(t *testing.T) {
	pages := []Page{
		{ID: "B", Updated: mustTime(t, "2026-04-10T00:00:00Z")},
		{ID: "A", Updated: mustTime(t, "2026-03-01T00:00:00Z")},
		{ID: "C", Updated: mustTime(t, "2026-04-20T00:00:00Z")},
	}
	if err := SortPages(pages, "updated", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"A", "B", "C"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesByCreated(t *testing.T) {
	pages := []Page{
		{ID: "B", Created: mustTime(t, "2026-04-10T00:00:00Z")},
		{ID: "A", Created: mustTime(t, "2026-03-01T00:00:00Z")},
		{ID: "C", Created: mustTime(t, "2026-04-20T00:00:00Z")},
	}
	if err := SortPages(pages, "created", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"A", "B", "C"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesBySpace(t *testing.T) {
	pages := []Page{
		{ID: "2", Space: "ENG"},
		{ID: "1", Space: "DOCS"},
		{ID: "3", Space: "OPS"},
	}
	if err := SortPages(pages, "space", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"1", "2", "3"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesByAuthor(t *testing.T) {
	pages := []Page{
		{ID: "2", Author: "bob"},
		{ID: "1", Author: "alice"},
		{ID: "3", Author: "carol"},
	}
	if err := SortPages(pages, "author", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"1", "2", "3"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesByID(t *testing.T) {
	pages := []Page{
		{ID: "200"},
		{ID: "100"},
		{ID: "300"},
	}
	if err := SortPages(pages, "id", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"100", "200", "300"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesByURL(t *testing.T) {
	pages := []Page{
		{ID: "2", URL: "https://example.atlassian.net/wiki/b"},
		{ID: "1", URL: "https://example.atlassian.net/wiki/a"},
		{ID: "3", URL: "https://example.atlassian.net/wiki/c"},
	}
	if err := SortPages(pages, "url", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"1", "2", "3"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesReverse(t *testing.T) {
	pages := []Page{
		{ID: "A", Updated: mustTime(t, "2026-03-01T00:00:00Z")},
		{ID: "B", Updated: mustTime(t, "2026-04-10T00:00:00Z")},
	}
	if err := SortPages(pages, "updated", true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pages[0].ID != "B" || pages[1].ID != "A" {
		t.Errorf("reverse updated: got %q,%q want B,A", pages[0].ID, pages[1].ID)
	}
}

func TestSortPagesReverseTitle(t *testing.T) {
	pages := []Page{
		{ID: "1", Title: "Alpha"},
		{ID: "2", Title: "Bravo"},
	}
	if err := SortPages(pages, "title", true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pages[0].ID != "2" || pages[1].ID != "1" {
		t.Errorf("reverse title: got %q,%q want 2,1", pages[0].ID, pages[1].ID)
	}
}

func TestSortPagesDefaultIsUpdatedDesc(t *testing.T) {
	pages := []Page{
		{ID: "A", Updated: mustTime(t, "2026-03-01T00:00:00Z")},
		{ID: "B", Updated: mustTime(t, "2026-04-10T00:00:00Z")},
		{ID: "C", Updated: mustTime(t, "2026-04-20T00:00:00Z")},
	}
	if err := SortPages(pages, "", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"C", "B", "A"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesInvalidField(t *testing.T) {
	pages := []Page{{ID: "X"}}
	err := SortPages(pages, "bogus", false)
	if err == nil {
		t.Fatal("expected error for invalid sort field, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "bogus") {
		t.Errorf("error should name the field, got: %v", msg)
	}
	for _, valid := range ValidSortFields {
		if !strings.Contains(msg, valid) {
			t.Errorf("error should list valid option %q, got: %v", valid, msg)
		}
	}
}

func TestValidSortFieldsExact(t *testing.T) {
	want := []string{"title", "updated", "created", "age", "space", "author", "id", "url"}
	if len(ValidSortFields) != len(want) {
		t.Fatalf("ValidSortFields len: got %d (%v), want %d (%v)",
			len(ValidSortFields), ValidSortFields, len(want), want)
	}
	for i, w := range want {
		if ValidSortFields[i] != w {
			t.Errorf("ValidSortFields[%d]: got %q, want %q", i, ValidSortFields[i], w)
		}
	}
}

func TestSortPagesDefaultReverseIsUpdatedAsc(t *testing.T) {
	pages := []Page{
		{ID: "B", Updated: mustTime(t, "2026-04-10T00:00:00Z")},
		{ID: "C", Updated: mustTime(t, "2026-04-20T00:00:00Z")},
		{ID: "A", Updated: mustTime(t, "2026-03-01T00:00:00Z")},
	}
	if err := SortPages(pages, "", true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"A", "B", "C"}
	for i, want := range wantOrder {
		if pages[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, pages[i].ID, want)
		}
	}
}

func TestSortPagesByAgeMatchesCreated(t *testing.T) {
	mk := func() []Page {
		return []Page{
			{ID: "B", Created: mustTime(t, "2026-04-10T00:00:00Z")},
			{ID: "A", Created: mustTime(t, "2026-03-01T00:00:00Z")},
			{ID: "D", Created: mustTime(t, "2026-01-15T00:00:00Z")},
			{ID: "C", Created: mustTime(t, "2026-04-20T00:00:00Z")},
		}
	}
	byCreated := mk()
	byAge := mk()
	if err := SortPages(byCreated, "created", false); err != nil {
		t.Fatalf("created sort: %v", err)
	}
	if err := SortPages(byAge, "age", false); err != nil {
		t.Fatalf("age sort: %v", err)
	}
	if len(byCreated) != len(byAge) {
		t.Fatalf("length mismatch: %d vs %d", len(byCreated), len(byAge))
	}
	for i := range byCreated {
		if byCreated[i].ID != byAge[i].ID {
			t.Errorf("index %d: created=%q age=%q; expected identical",
				i, byCreated[i].ID, byAge[i].ID)
		}
	}
}

func TestSortSpacesByKey(t *testing.T) {
	spaces := []Space{
		{ID: "2", Key: "ENG", Name: "Engineering"},
		{ID: "1", Key: "DOCS", Name: "Documentation"},
		{ID: "3", Key: "OPS", Name: "Operations"},
	}
	if err := SortSpaces(spaces, "key", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"1", "2", "3"}
	for i, want := range wantOrder {
		if spaces[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, spaces[i].ID, want)
		}
	}
}

func TestSortSpacesByName(t *testing.T) {
	spaces := []Space{
		{ID: "2", Key: "ENG", Name: "Engineering"},
		{ID: "1", Key: "DOCS", Name: "Documentation"},
		{ID: "3", Key: "OPS", Name: "Operations"},
	}
	if err := SortSpaces(spaces, "name", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Alphabetical by Name: Documentation, Engineering, Operations
	wantOrder := []string{"1", "2", "3"}
	for i, want := range wantOrder {
		if spaces[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, spaces[i].ID, want)
		}
	}
}

func TestSortSpacesByType(t *testing.T) {
	spaces := []Space{
		{ID: "2", Key: "A", Type: "personal"},
		{ID: "1", Key: "B", Type: "global"},
	}
	if err := SortSpaces(spaces, "type", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spaces[0].ID != "1" || spaces[1].ID != "2" {
		t.Errorf("type sort: got %q,%q want 1,2", spaces[0].ID, spaces[1].ID)
	}
}

func TestSortSpacesByID(t *testing.T) {
	spaces := []Space{
		{ID: "200", Key: "B"},
		{ID: "100", Key: "A"},
		{ID: "300", Key: "C"},
	}
	if err := SortSpaces(spaces, "id", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"100", "200", "300"}
	for i, want := range wantOrder {
		if spaces[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, spaces[i].ID, want)
		}
	}
}

func TestSortSpacesReverse(t *testing.T) {
	spaces := []Space{
		{ID: "1", Key: "DOCS"},
		{ID: "2", Key: "ENG"},
	}
	if err := SortSpaces(spaces, "key", true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if spaces[0].ID != "2" || spaces[1].ID != "1" {
		t.Errorf("reverse key: got %q,%q want 2,1", spaces[0].ID, spaces[1].ID)
	}
}

func TestSortSpacesDefaultIsKeyAsc(t *testing.T) {
	spaces := []Space{
		{ID: "2", Key: "ENG"},
		{ID: "1", Key: "DOCS"},
		{ID: "3", Key: "OPS"},
	}
	if err := SortSpaces(spaces, "", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	wantOrder := []string{"1", "2", "3"}
	for i, want := range wantOrder {
		if spaces[i].ID != want {
			t.Errorf("index %d: got %q, want %q", i, spaces[i].ID, want)
		}
	}
}

func TestSortSpacesInvalidField(t *testing.T) {
	spaces := []Space{{ID: "X", Key: "X"}}
	err := SortSpaces(spaces, "bogus", false)
	if err == nil {
		t.Fatal("expected error for invalid sort field, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "bogus") {
		t.Errorf("error should name the field, got: %v", msg)
	}
	for _, valid := range ValidSpaceSortFields {
		if !strings.Contains(msg, valid) {
			t.Errorf("error should list valid option %q, got: %v", valid, msg)
		}
	}
}

func TestValidSpaceSortFieldsExact(t *testing.T) {
	want := []string{"key", "name", "type", "id"}
	if len(ValidSpaceSortFields) != len(want) {
		t.Fatalf("ValidSpaceSortFields len: got %d (%v), want %d (%v)",
			len(ValidSpaceSortFields), ValidSpaceSortFields, len(want), want)
	}
	for i, w := range want {
		if ValidSpaceSortFields[i] != w {
			t.Errorf("ValidSpaceSortFields[%d]: got %q, want %q", i, ValidSpaceSortFields[i], w)
		}
	}
}

func TestSortPagesTimeTiebreakOnID(t *testing.T) {
	ts := mustTime(t, "2026-04-10T00:00:00Z")
	// Forward: identical Updated, lower ID first.
	pages := []Page{
		{ID: "200", Updated: ts},
		{ID: "100", Updated: ts},
	}
	if err := SortPages(pages, "updated", false); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pages[0].ID != "100" || pages[1].ID != "200" {
		t.Errorf("forward tiebreak: got %q,%q want 100,200",
			pages[0].ID, pages[1].ID)
	}
	// Reverse: tiebreak direction must NOT flip — still lower ID first.
	pages = []Page{
		{ID: "200", Updated: ts},
		{ID: "100", Updated: ts},
	}
	if err := SortPages(pages, "updated", true); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if pages[0].ID != "100" || pages[1].ID != "200" {
		t.Errorf("reverse tiebreak: got %q,%q want 100,200 (tiebreak shouldn't flip)",
			pages[0].ID, pages[1].ID)
	}
}
