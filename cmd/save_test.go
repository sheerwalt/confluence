package cmd

import "testing"

// TestSanitizeFilename exhaustively covers the rules documented on
// sanitizeFilename: reserved-character strip, whitespace collapse,
// leading/trailing whitespace-and-dot trim, Unicode preservation.
//
// Each reserved character is exercised individually so a future
// reviewer can see at a glance which rules are load-bearing.
func TestSanitizeFilename(t *testing.T) {
	cases := []struct {
		name  string
		input string
		want  string
	}{
		{"simple passthrough", "My Page", "My Page"},
		{"forward slash stripped", "Q3/Plans", "Q3Plans"},
		{"backslash stripped", "foo\\bar", "foobar"},
		{"colon stripped", "RFC: Auth", "RFC Auth"},
		{"asterisk stripped", "WIP*", "WIP"},
		{"question mark stripped", "Why?", "Why"},
		{"double quote stripped", "She said \"hi\"", "She said hi"},
		{"angle brackets stripped", "a<b>c", "abc"},
		{"pipe stripped", "a|b", "ab"},
		{"whitespace run collapses", "a   b\tc\nd", "a b c d"},
		{"leading and trailing whitespace trimmed", "   hello   ", "hello"},
		{"trailing dots trimmed", "Notes...", "Notes"},
		{"empty input yields empty", "", ""},
		{"all reserved yields empty", "/\\:*?\"<>|", ""},
		{"control chars stripped", "a\x00b\x07c", "abc"},
		{"unicode letters preserved", "Café résumé 日本語", "Café résumé 日本語"},
		{"emoji preserved", "Launch 🚀 plan", "Launch 🚀 plan"},
		{"mixed strip-and-collapse", "  Foo  /  Bar  ", "Foo Bar"},
	}
	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			got := sanitizeFilename(tc.input)
			if got != tc.want {
				t.Fatalf("sanitizeFilename(%q) = %q, want %q", tc.input, got, tc.want)
			}
		})
	}
}
