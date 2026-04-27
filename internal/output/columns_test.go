package output

import (
	"strings"
	"testing"
	"time"
)

// samplePage returns a fully populated Page for column-rendering tests.
// Created ten days before `now`, Updated five days before, so age tests
// land on deterministic "10d" / "5d" style strings.
func samplePage(now time.Time) Page {
	return Page{
		ID:      "12345",
		Title:   "Release notes",
		Space:   "DOCS",
		Author:  "Alice Example",
		Created: now.Add(-10 * 24 * time.Hour),
		Updated: now.Add(-5 * 24 * time.Hour),
		URL:     "https://example.atlassian.net/wiki/spaces/DOCS/pages/12345",
		Labels:  []string{"release", "docs"},
	}
}

func TestRenderPageColumnID(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	got, err := RenderPageColumn(p, "id", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "12345" {
		t.Errorf("id: got %q, want %q", got, "12345")
	}
}

func TestRenderPageColumnTitle(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	got, err := RenderPageColumn(p, "title", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Release notes" {
		t.Errorf("title: got %q, want %q", got, "Release notes")
	}
}

func TestRenderPageColumnSpace(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	got, err := RenderPageColumn(p, "space", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "DOCS" {
		t.Errorf("space: got %q, want %q", got, "DOCS")
	}
}

func TestRenderPageColumnUpdated(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	got, err := RenderPageColumn(p, "updated", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Updated == now - 5 days == 2026-04-16
	if !strings.Contains(got, "2026-04-16") {
		t.Errorf("updated: got %q, want to contain 2026-04-16", got)
	}
}

func TestRenderPageColumnCreated(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	got, err := RenderPageColumn(p, "created", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	// Created == now - 10 days == 2026-04-11
	if !strings.Contains(got, "2026-04-11") {
		t.Errorf("created: got %q, want to contain 2026-04-11", got)
	}
}

func TestRenderPageColumnAuthor(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	got, err := RenderPageColumn(p, "author", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Alice Example" {
		t.Errorf("author: got %q, want %q", got, "Alice Example")
	}
}

func TestRenderPageColumnURL(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	got, err := RenderPageColumn(p, "url", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "https://example.atlassian.net/wiki/spaces/DOCS/pages/12345"
	if got != want {
		t.Errorf("url: got %q, want %q", got, want)
	}
}

func TestRenderPageColumnAge(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	// Created is 10 days before now. Expect "10d".
	got, err := RenderPageColumn(p, "age", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "10d" {
		t.Errorf("age: got %q, want %q", got, "10d")
	}
}

func TestRenderPageColumnAgeRelativeNow(t *testing.T) {
	// Pass a different `now` and confirm age changes. Page was created at
	// a fixed instant; moving `now` forward 20 days should make age 30d.
	created := time.Date(2026, 4, 11, 0, 0, 0, 0, time.UTC)
	p := Page{ID: "1", Created: created}
	later := time.Date(2026, 5, 11, 0, 0, 0, 0, time.UTC) // 30 days after created
	got, err := RenderPageColumn(p, "age", later)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "30d" {
		t.Errorf("age(later): got %q, want %q", got, "30d")
	}
}

// TestRenderPageColumnAgeFuture guards against negative ages like
// "-3d" when a page's Created time is in the future (clock skew, stale
// caches, or Confluence quirks). Future-dated pages render "0d".
func TestRenderPageColumnAgeFuture(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := Page{ID: "1", Created: now.Add(3 * 24 * time.Hour)}
	got, err := RenderPageColumn(p, "age", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "0d" {
		t.Errorf("age(future): got %q, want %q", got, "0d")
	}
}

func TestRenderPageColumnLabels(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	got, err := RenderPageColumn(p, "labels", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "release, docs" {
		t.Errorf("labels: got %q, want %q", got, "release, docs")
	}
}

func TestRenderPageColumnLabelsEmpty(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	p.Labels = nil
	got, err := RenderPageColumn(p, "labels", now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "" {
		t.Errorf("labels(empty): got %q, want empty string", got)
	}
}

func TestRenderPageColumnUnknown(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	_, err := RenderPageColumn(p, "bogus", now)
	if err == nil {
		t.Fatal("expected error for unknown column, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "bogus") {
		t.Errorf("error should mention the bad column name, got: %v", msg)
	}
	// Error should list valid options.
	for _, valid := range ValidPageColumns {
		if !strings.Contains(msg, valid) {
			t.Errorf("error should list valid option %q, got: %v", valid, msg)
		}
	}
}

func TestDefaultPageColumns(t *testing.T) {
	want := []string{"id", "title", "space", "updated", "author"}
	if len(DefaultPageColumns) != len(want) {
		t.Fatalf("DefaultPageColumns len: got %d (%v), want %d (%v)",
			len(DefaultPageColumns), DefaultPageColumns, len(want), want)
	}
	for i, w := range want {
		if DefaultPageColumns[i] != w {
			t.Errorf("DefaultPageColumns[%d]: got %q, want %q", i, DefaultPageColumns[i], w)
		}
	}
}

func TestValidPageColumnsExact(t *testing.T) {
	want := []string{"id", "title", "space", "updated", "created", "author", "url", "age", "labels"}
	if len(ValidPageColumns) != len(want) {
		t.Fatalf("ValidPageColumns len: got %d (%v), want %d (%v)",
			len(ValidPageColumns), ValidPageColumns, len(want), want)
	}
	for _, w := range want {
		found := false
		for _, v := range ValidPageColumns {
			if v == w {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ValidPageColumns missing %q: %v", w, ValidPageColumns)
		}
	}
}

// TestRenderPageColumnsCustomList exercises a caller who picks only two
// columns and verifies every one renders while others are never touched.
func TestRenderPageColumnsCustomList(t *testing.T) {
	now := time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
	p := samplePage(now)
	cols := []string{"title", "author"}
	got := make([]string, 0, len(cols))
	for _, c := range cols {
		v, err := RenderPageColumn(p, c, now)
		if err != nil {
			t.Fatalf("render %q: %v", c, err)
		}
		got = append(got, v)
	}
	if got[0] != "Release notes" {
		t.Errorf("custom[0]: got %q, want %q", got[0], "Release notes")
	}
	if got[1] != "Alice Example" {
		t.Errorf("custom[1]: got %q, want %q", got[1], "Alice Example")
	}
	if len(got) != 2 {
		t.Errorf("custom list should produce exactly 2 values, got %d", len(got))
	}
}

// ------- Space column tests -------

func sampleSpace() Space {
	return Space{
		ID:   "98765",
		Key:  "DOCS",
		Name: "Documentation",
		Type: "global",
	}
}

func TestRenderSpaceColumnKey(t *testing.T) {
	s := sampleSpace()
	got, err := RenderSpaceColumn(s, "key")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "DOCS" {
		t.Errorf("key: got %q, want %q", got, "DOCS")
	}
}

func TestRenderSpaceColumnName(t *testing.T) {
	s := sampleSpace()
	got, err := RenderSpaceColumn(s, "name")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "Documentation" {
		t.Errorf("name: got %q, want %q", got, "Documentation")
	}
}

func TestRenderSpaceColumnType(t *testing.T) {
	s := sampleSpace()
	got, err := RenderSpaceColumn(s, "type")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "global" {
		t.Errorf("type: got %q, want %q", got, "global")
	}
}

func TestRenderSpaceColumnID(t *testing.T) {
	s := sampleSpace()
	got, err := RenderSpaceColumn(s, "id")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != "98765" {
		t.Errorf("id: got %q, want %q", got, "98765")
	}
}

func TestRenderSpaceColumnUnknown(t *testing.T) {
	s := sampleSpace()
	_, err := RenderSpaceColumn(s, "bogus")
	if err == nil {
		t.Fatal("expected error for unknown column, got nil")
	}
	msg := err.Error()
	if !strings.Contains(msg, "bogus") {
		t.Errorf("error should mention the bad column name, got: %v", msg)
	}
	for _, valid := range ValidSpaceColumns {
		if !strings.Contains(msg, valid) {
			t.Errorf("error should list valid option %q, got: %v", valid, msg)
		}
	}
}

func TestDefaultSpaceColumns(t *testing.T) {
	want := []string{"key", "name", "type", "id"}
	if len(DefaultSpaceColumns) != len(want) {
		t.Fatalf("DefaultSpaceColumns len: got %d (%v), want %d (%v)",
			len(DefaultSpaceColumns), DefaultSpaceColumns, len(want), want)
	}
	for i, w := range want {
		if DefaultSpaceColumns[i] != w {
			t.Errorf("DefaultSpaceColumns[%d]: got %q, want %q", i, DefaultSpaceColumns[i], w)
		}
	}
}

func TestValidSpaceColumnsExact(t *testing.T) {
	want := []string{"key", "name", "type", "id"}
	if len(ValidSpaceColumns) != len(want) {
		t.Fatalf("ValidSpaceColumns len: got %d (%v), want %d (%v)",
			len(ValidSpaceColumns), ValidSpaceColumns, len(want), want)
	}
	for _, w := range want {
		found := false
		for _, v := range ValidSpaceColumns {
			if v == w {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("ValidSpaceColumns missing %q: %v", w, ValidSpaceColumns)
		}
	}
}
