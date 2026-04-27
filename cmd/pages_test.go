package cmd

import (
	"testing"
	"time"
)

// TestParseSinceFlag covers the five shapes parseSinceFlag accepts:
// empty, absolute date, duration-ago (d/h/w), unknown unit, and
// unparseable input. Duration cases use an approximate comparison
// because parseSinceFlag calls time.Now() internally — we allow a
// small wiggle so a slow CI machine doesn't fail.
func TestParseSinceFlag(t *testing.T) {
	// Wiggle room for duration-based cases: parseSinceFlag computes
	// time.Now().Add(-d), and the test computes its own reference Now
	// afterwards. A few seconds covers even the slowest CI.
	const tolerance = 5 * time.Second

	t.Run("empty returns zero time and nil error", func(t *testing.T) {
		got, err := parseSinceFlag("")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if !got.IsZero() {
			t.Fatalf("want zero time, got %v", got)
		}
	})

	t.Run("absolute date parses", func(t *testing.T) {
		got, err := parseSinceFlag("2026-01-15")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
		if !got.Equal(want) {
			t.Fatalf("want %v, got %v", want, got)
		}
	})

	t.Run("duration days", func(t *testing.T) {
		got, err := parseSinceFlag("30d")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := time.Now().Add(-30 * 24 * time.Hour)
		if diff := got.Sub(want); diff > tolerance || diff < -tolerance {
			t.Fatalf("want ~%v, got %v (diff %v)", want, got, diff)
		}
	})

	t.Run("duration hours", func(t *testing.T) {
		got, err := parseSinceFlag("6h")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := time.Now().Add(-6 * time.Hour)
		if diff := got.Sub(want); diff > tolerance || diff < -tolerance {
			t.Fatalf("want ~%v, got %v (diff %v)", want, got, diff)
		}
	})

	t.Run("duration weeks", func(t *testing.T) {
		got, err := parseSinceFlag("2w")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := time.Now().Add(-2 * 7 * 24 * time.Hour)
		if diff := got.Sub(want); diff > tolerance || diff < -tolerance {
			t.Fatalf("want ~%v, got %v (diff %v)", want, got, diff)
		}
	})

	t.Run("whitespace is trimmed", func(t *testing.T) {
		got, err := parseSinceFlag("  2026-01-15  ")
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		want := time.Date(2026, 1, 15, 0, 0, 0, 0, time.UTC)
		if !got.Equal(want) {
			t.Fatalf("want %v, got %v", want, got)
		}
	})

	t.Run("unknown unit errors with unit name", func(t *testing.T) {
		_, err := parseSinceFlag("30x")
		if err == nil {
			t.Fatal("expected error for unknown unit, got nil")
		}
		// Error should mention the unit so users can fix their input.
		if !containsSubstr(err.Error(), "x") {
			t.Fatalf("error %q should mention unit %q", err.Error(), "x")
		}
	})

	t.Run("unparseable garbage errors", func(t *testing.T) {
		_, err := parseSinceFlag("abc")
		if err == nil {
			t.Fatal("expected error for garbage input, got nil")
		}
	})

	t.Run("bad number before valid unit errors", func(t *testing.T) {
		_, err := parseSinceFlag("xyzd")
		if err == nil {
			t.Fatal("expected error for non-numeric count, got nil")
		}
	})
}

// containsSubstr is a tiny helper so the test file doesn't pull strings
// in just for a single substring check.
func containsSubstr(haystack, needle string) bool {
	for i := 0; i+len(needle) <= len(haystack); i++ {
		if haystack[i:i+len(needle)] == needle {
			return true
		}
	}
	return false
}
