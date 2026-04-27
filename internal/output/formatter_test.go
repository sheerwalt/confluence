package output

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

// fixedNow is the reference instant used across formatter tests so date
// columns render predictable strings. Matches the value used in
// columns_test.go for consistency.
func fixedNow() time.Time {
	return time.Date(2026, 4, 21, 0, 0, 0, 0, time.UTC)
}

func samplePages(now time.Time) []Page {
	return []Page{
		{
			ID:      "1001",
			Title:   "Release notes",
			Space:   "DOCS",
			Author:  "Alice Example",
			Created: now.Add(-10 * 24 * time.Hour),
			Updated: now.Add(-5 * 24 * time.Hour),
			URL:     "https://example.atlassian.net/wiki/pages/1001",
			Labels:  []string{"release"},
		},
		{
			ID:      "2002",
			Title:   "Runbook",
			Space:   "OPS",
			Author:  "Bob Example",
			Created: now.Add(-30 * 24 * time.Hour),
			Updated: now.Add(-1 * 24 * time.Hour),
			URL:     "https://example.atlassian.net/wiki/pages/2002",
		},
	}
}

func sampleSpaces() []Space {
	return []Space{
		{ID: "10", Key: "DOCS", Name: "Documentation", Type: "global"},
		{ID: "20", Key: "OPS", Name: "Operations", Type: "global"},
	}
}

// -------- RenderPageTable --------

func TestRenderPageTable(t *testing.T) {
	now := fixedNow()
	pages := samplePages(now)

	t.Run("default columns include header", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderPageTable(pages, DefaultPageColumns, now, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) != 1+len(pages) {
			t.Fatalf("expected %d lines (header + rows), got %d:\n%s", 1+len(pages), len(lines), out)
		}
		header := lines[0]
		for _, col := range DefaultPageColumns {
			// Headers are upper-case for visibility.
			if !strings.Contains(header, strings.ToUpper(col)) {
				t.Errorf("header missing column %q (upper): %q", col, header)
			}
		}
	})

	t.Run("rows contain values", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderPageTable(pages, DefaultPageColumns, now, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		for _, want := range []string{"1001", "Release notes", "DOCS", "Alice Example", "2002", "Runbook", "OPS", "Bob Example"} {
			if !strings.Contains(out, want) {
				t.Errorf("output missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("columns are aligned", func(t *testing.T) {
		// Using the ID column (varying widths) and TITLE column, confirm the
		// title column starts at the same byte offset on every row.
		var buf bytes.Buffer
		cols := []string{"id", "title"}
		if err := RenderPageTable(pages, cols, now, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) < 2 {
			t.Fatalf("expected at least 2 lines, got:\n%s", out)
		}
		// Find the column offset of "TITLE" in the header; each row must have
		// its title at the exact same offset. tabwriter pads with spaces.
		titleOffset := strings.Index(lines[0], "TITLE")
		if titleOffset < 0 {
			t.Fatalf("TITLE header not found in: %q", lines[0])
		}
		for i, row := range lines[1:] {
			// The row's ID is short, then whitespace, then the title begins
			// where TITLE is in the header.
			if len(row) <= titleOffset {
				t.Errorf("row %d too short to align with TITLE column (offset %d): %q", i, titleOffset, row)
				continue
			}
			// The char at titleOffset should be the start of the title (non-space).
			if row[titleOffset] == ' ' {
				t.Errorf("row %d: expected title to start at offset %d, got space: %q", i, titleOffset, row)
			}
		}
	})

	t.Run("custom column list honored", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderPageTable(pages, []string{"title", "author"}, now, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		if strings.Contains(out, "1001") || strings.Contains(out, "2002") {
			t.Errorf("output should not contain IDs when not requested:\n%s", out)
		}
		if strings.Contains(out, "DOCS") || strings.Contains(out, "OPS") {
			t.Errorf("output should not contain spaces when not requested:\n%s", out)
		}
		if !strings.Contains(out, "Release notes") || !strings.Contains(out, "Alice Example") {
			t.Errorf("output missing expected values:\n%s", out)
		}
	})

	t.Run("unknown column surfaces error", func(t *testing.T) {
		var buf bytes.Buffer
		err := RenderPageTable(pages, []string{"bogus"}, now, &buf)
		if err == nil {
			t.Fatal("expected error for unknown column, got nil")
		}
		if !strings.Contains(err.Error(), "bogus") {
			t.Errorf("error should mention bad column: %v", err)
		}
	})

	t.Run("empty pages still writes header", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderPageTable(nil, DefaultPageColumns, now, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, "TITLE") {
			t.Errorf("expected header with empty pages, got: %q", out)
		}
	})
}

// -------- RenderSpaceTable --------

func TestRenderSpaceTable(t *testing.T) {
	spaces := sampleSpaces()

	t.Run("default columns include header", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderSpaceTable(spaces, DefaultSpaceColumns, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) != 1+len(spaces) {
			t.Fatalf("expected %d lines (header + rows), got %d:\n%s", 1+len(spaces), len(lines), out)
		}
		for _, col := range DefaultSpaceColumns {
			if !strings.Contains(lines[0], strings.ToUpper(col)) {
				t.Errorf("header missing column %q (upper): %q", col, lines[0])
			}
		}
	})

	t.Run("rows contain values", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderSpaceTable(spaces, DefaultSpaceColumns, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		for _, want := range []string{"DOCS", "Documentation", "OPS", "Operations", "global"} {
			if !strings.Contains(out, want) {
				t.Errorf("output missing %q:\n%s", want, out)
			}
		}
	})

	t.Run("columns are aligned", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderSpaceTable(spaces, []string{"key", "name"}, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		nameOffset := strings.Index(lines[0], "NAME")
		if nameOffset < 0 {
			t.Fatalf("NAME header not found in: %q", lines[0])
		}
		for i, row := range lines[1:] {
			if len(row) <= nameOffset || row[nameOffset] == ' ' {
				t.Errorf("row %d: expected NAME to align at offset %d: %q", i, nameOffset, row)
			}
		}
	})

	t.Run("unknown column surfaces error", func(t *testing.T) {
		var buf bytes.Buffer
		err := RenderSpaceTable(spaces, []string{"bogus"}, &buf)
		if err == nil {
			t.Fatal("expected error for unknown column, got nil")
		}
		if !strings.Contains(err.Error(), "bogus") {
			t.Errorf("error should mention bad column: %v", err)
		}
	})
}

// -------- RenderJSON --------

func TestRenderJSON(t *testing.T) {
	t.Run("round-trips struct", func(t *testing.T) {
		type sample struct {
			Name  string   `json:"name"`
			Count int      `json:"count"`
			Tags  []string `json:"tags"`
		}
		in := sample{Name: "alpha", Count: 3, Tags: []string{"a", "b"}}
		var buf bytes.Buffer
		if err := RenderJSON(in, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var out sample
		if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
			t.Fatalf("output is not valid JSON: %v\nbody: %s", err, buf.String())
		}
		if out.Name != in.Name || out.Count != in.Count || len(out.Tags) != len(in.Tags) {
			t.Errorf("round-trip mismatch: got %+v, want %+v", out, in)
		}
	})

	t.Run("indent is two spaces", func(t *testing.T) {
		in := map[string]any{"k": "v"}
		var buf bytes.Buffer
		if err := RenderJSON(in, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		body := buf.String()
		// Expect a line starting with exactly "  " before the key.
		if !strings.Contains(body, "\n  \"k\"") {
			t.Errorf("expected 2-space indent, got:\n%s", body)
		}
		// No 4-space indent at the top level.
		if strings.Contains(body, "\n    \"k\"") {
			t.Errorf("unexpected 4-space indent, got:\n%s", body)
		}
	})

	t.Run("trailing newline", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderJSON(map[string]int{"x": 1}, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		body := buf.String()
		if !strings.HasSuffix(body, "\n") {
			t.Errorf("expected trailing newline, got: %q", body)
		}
		// Exactly one trailing newline (not two).
		if strings.HasSuffix(body, "\n\n") {
			t.Errorf("expected single trailing newline, got: %q", body)
		}
	})

	t.Run("slice round-trips", func(t *testing.T) {
		in := []Page{{ID: "1", Title: "x"}, {ID: "2", Title: "y"}}
		var buf bytes.Buffer
		if err := RenderJSON(in, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		var out []Page
		if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
			t.Fatalf("output is not valid JSON: %v\nbody: %s", err, buf.String())
		}
		if len(out) != 2 || out[0].ID != "1" || out[1].Title != "y" {
			t.Errorf("round-trip mismatch: got %+v", out)
		}
	})
}

// -------- RenderLabeledLines --------

func TestRenderLabeledLines(t *testing.T) {
	t.Run("produces key-value pairs", func(t *testing.T) {
		pairs := [][2]string{
			{"Title", "My Page"},
			{"Space", "DEV"},
			{"Author", "Alice"},
		}
		var buf bytes.Buffer
		if err := RenderLabeledLines(pairs, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		for _, p := range pairs {
			if !strings.Contains(out, p[0]+":") {
				t.Errorf("output missing label %q:\n%s", p[0], out)
			}
			if !strings.Contains(out, p[1]) {
				t.Errorf("output missing value %q:\n%s", p[1], out)
			}
		}
	})

	t.Run("key padded to align values", func(t *testing.T) {
		pairs := [][2]string{
			{"Title", "Foo"},
			{"Created", "2026-04-11"}, // longest key at 7 chars
			{"Space", "DEV"},
		}
		var buf bytes.Buffer
		if err := RenderLabeledLines(pairs, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		lines := strings.Split(strings.TrimRight(out, "\n"), "\n")
		if len(lines) != len(pairs) {
			t.Fatalf("expected %d lines, got %d:\n%s", len(pairs), len(lines), out)
		}
		// Values should all start at the same column. Find where the first
		// value starts, then assert the rest match.
		findValueCol := func(line, value string) int {
			return strings.Index(line, value)
		}
		want := findValueCol(lines[0], "Foo")
		if want < 0 {
			t.Fatalf("could not locate value in first line: %q", lines[0])
		}
		got := findValueCol(lines[1], "2026-04-11")
		if got != want {
			t.Errorf("values not aligned: line0 value at %d, line1 at %d:\n%s", want, got, out)
		}
		got2 := findValueCol(lines[2], "DEV")
		if got2 != want {
			t.Errorf("values not aligned: line0 at %d, line2 at %d:\n%s", want, got2, out)
		}
	})

	t.Run("empty pairs no output", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderLabeledLines(nil, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if buf.Len() != 0 {
			t.Errorf("expected empty output, got: %q", buf.String())
		}
	})

	t.Run("single pair still works", func(t *testing.T) {
		var buf bytes.Buffer
		if err := RenderLabeledLines([][2]string{{"K", "V"}}, &buf); err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		out := buf.String()
		if !strings.Contains(out, "K:") || !strings.Contains(out, "V") {
			t.Errorf("single pair output wrong: %q", out)
		}
	})
}
